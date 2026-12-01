package main

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

const ereportInstallerFile = "installer.msi"

var (
	errEreportInstallerType  = errors.New("installer type")
	errEreportInstallerLarge = errors.New("installer large")
	ereportInstallerMagic    = []byte{0xd0, 0xcf, 0x11, 0xe0, 0xa1, 0xb1, 0x1a, 0xe1}
)

type ereportInstallerMeta struct {
	Name       string `json:"name"`
	Size       int64  `json:"size"`
	UploadedAt string `json:"uploadedAt,omitempty"`
}

func installerDisplayName(raw string) (string, bool) {
	raw = strings.ReplaceAll(raw, "\\", "/")
	raw = strings.ReplaceAll(raw, "\x00", "")
	base := filepath.Base(strings.TrimSpace(raw))
	if base == "." || base == ".." || base == "/" || strings.Contains(base, "..") || strings.ContainsAny(base, `/\`) {
		return "", false
	}
	if !strings.EqualFold(filepath.Ext(base), ".msi") {
		return "", false
	}
	if len(base) > 180 {
		base = base[:176] + ".msi"
	}
	return base, true
}

func (fs *ereportFS) installerPaths(ownerUserID, orgID, reportID string) (string, string, error) {
	dir, err := fs.reportDir(ownerUserID, orgID, reportID)
	if err != nil {
		return "", "", err
	}
	return filepath.Join(dir, ereportInstallerFile), filepath.Join(dir, "installer.json"), nil
}

func (fs *ereportFS) saveInstaller(ownerUserID, orgID, reportID, displayName string, src io.Reader, max int64) (ereportInstallerMeta, error) {
	if max <= 0 {
		max = defaultMaxInstallerBytes
	}
	if max < int64(len(ereportInstallerMagic)) {
		return ereportInstallerMeta{}, errEreportInstallerLarge
	}
	msiPath, metaPath, err := fs.installerPaths(ownerUserID, orgID, reportID)
	if err != nil {
		return ereportInstallerMeta{}, err
	}
	header := make([]byte, len(ereportInstallerMagic))
	if _, err := io.ReadFull(src, header); err != nil || !bytes.Equal(header, ereportInstallerMagic) {
		return ereportInstallerMeta{}, errEreportInstallerType
	}
	if err := fs.ensureRoot(); err != nil {
		return ereportInstallerMeta{}, err
	}
	if err := os.MkdirAll(filepath.Dir(msiPath), 0750); err != nil {
		return ereportInstallerMeta{}, err
	}
	if err := os.MkdirAll(fs.tmpDir, 0750); err != nil {
		return ereportInstallerMeta{}, err
	}
	tmp, err := os.CreateTemp(fs.tmpDir, "ereport-msi-")
	if err != nil {
		return ereportInstallerMeta{}, err
	}
	tmpName := tmp.Name()
	kept := false
	defer func() {
		if !kept {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(header); err != nil {
		_ = tmp.Close()
		return ereportInstallerMeta{}, err
	}
	room := max - int64(len(header))
	copied, err := io.Copy(tmp, io.LimitReader(src, room+1))
	if err != nil {
		_ = tmp.Close()
		return ereportInstallerMeta{}, err
	}
	if copied > room {
		_ = tmp.Close()
		return ereportInstallerMeta{}, errEreportInstallerLarge
	}
	if err := tmp.Chmod(0640); err != nil {
		_ = tmp.Close()
		return ereportInstallerMeta{}, err
	}
	if err := tmp.Close(); err != nil {
		return ereportInstallerMeta{}, err
	}
	if err := os.Rename(tmpName, msiPath); err != nil {
		if copyErr := copyFileMode(tmpName, msiPath, 0640); copyErr != nil {
			return ereportInstallerMeta{}, copyErr
		}
		_ = os.Remove(tmpName)
	}
	kept = true
	meta := ereportInstallerMeta{
		Name:       displayName,
		Size:       int64(len(header)) + copied,
		UploadedAt: nowRFC3339(),
	}
	if err := fs.writeJSON(metaPath, meta); err != nil {
		_ = os.Remove(msiPath)
		return ereportInstallerMeta{}, err
	}
	_ = os.Chmod(msiPath, 0640)
	return meta, nil
}

func (fs *ereportFS) statInstaller(ownerUserID, orgID, reportID string) (ereportInstallerMeta, string, error) {
	msiPath, metaPath, err := fs.installerPaths(ownerUserID, orgID, reportID)
	if err != nil {
		return ereportInstallerMeta{}, "", err
	}
	st, err := os.Stat(msiPath)
	if err != nil {
		if os.IsNotExist(err) {
			return ereportInstallerMeta{}, "", errEreportNotFound
		}
		return ereportInstallerMeta{}, "", err
	}
	meta := ereportInstallerMeta{Name: ereportInstallerFile, Size: st.Size()}
	if err := fs.readJSON(metaPath, &meta); err != nil && !errors.Is(err, errEreportNotFound) {
		return ereportInstallerMeta{}, "", err
	}
	name, ok := installerDisplayName(meta.Name)
	if !ok {
		name = ereportInstallerFile
	}
	meta.Name = name
	meta.Size = st.Size()
	return meta, msiPath, nil
}

func (a *App) installerLimit() int64 {
	if a.cfg.EreportMaxInstallerBytes > 0 {
		return a.cfg.EreportMaxInstallerBytes
	}
	return defaultMaxInstallerBytes
}

func (a *App) writeInstallerState(w http.ResponseWriter, r *http.Request, ownerUserID, orgID, reportID string) {
	info, _, err := a.ereport.statInstaller(ownerUserID, orgID, reportID)
	if err != nil {
		if errors.Is(err, errEreportNotFound) {
			writeJSON(w, http.StatusOK, map[string]any{"available": false})
			return
		}
		status := http.StatusInternalServerError
		code := "internal_error"
		if errors.Is(err, errEreportPath) || errors.Is(err, errEreportTraversal) {
			status = http.StatusForbidden
			code = "forbidden"
		}
		a.writeSafeError(w, r, status, code)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"available":  true,
		"name":       info.Name,
		"size":       info.Size,
		"uploadedAt": info.UploadedAt,
	})
}

func (a *App) serveEreportInstaller(w http.ResponseWriter, r *http.Request, ownerUserID, orgID, reportID, actorID string) {
	info, full, err := a.ereport.statInstaller(ownerUserID, orgID, reportID)
	if err != nil {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	a.auditEvent(r, "ereport_installer_download", "ok", actorID)
	a.mustLogf(r, "ereport.installer.download", "org", orgID, "report", reportID, "bytes", info.Size)
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", contentDispositionAttachment(info.Name))
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeFile(w, r, full)
}

func (a *App) saveEreportInstaller(w http.ResponseWriter, r *http.Request, ownerUserID, orgID, reportID string) {
	max := a.installerLimit()
	r.Body = http.MaxBytesReader(w, r.Body, max+1<<20)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		code := "invalid_request"
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			code = "payload_too_large"
		}
		a.writeSafeError(w, r, http.StatusBadRequest, code)
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	defer file.Close()
	name, ok := installerDisplayName(header.Filename)
	if !ok {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	meta, err := a.ereport.saveInstaller(ownerUserID, orgID, reportID, name, file, max)
	if err != nil {
		code := "internal_error"
		status := http.StatusInternalServerError
		switch {
		case errors.Is(err, errEreportInstallerType):
			code = "invalid_request"
			status = http.StatusBadRequest
		case errors.Is(err, errEreportInstallerLarge):
			code = "payload_too_large"
			status = http.StatusBadRequest
		case errors.Is(err, errEreportPath), errors.Is(err, errEreportTraversal):
			code = "forbidden"
			status = http.StatusForbidden
		}
		a.writeSafeError(w, r, status, code)
		return
	}
	a.auditEvent(r, "ereport_installer_upload", "ok", ownerUserID)
	a.mustLogf(r, "ereport.installer.upload", "org", orgID, "report", reportID, "bytes", meta.Size)
	writeJSON(w, http.StatusCreated, map[string]any{
		"available":  true,
		"name":       meta.Name,
		"size":       meta.Size,
		"uploadedAt": meta.UploadedAt,
	})
}

func (a *App) ereportGetInstallerHandler(w http.ResponseWriter, r *http.Request) {
	user := a.requireEreportUser(w, r)
	if user == nil {
		return
	}
	meta, _, ok := a.ownerLoadReport(w, r, user)
	if !ok {
		return
	}
	a.writeInstallerState(w, r, user.ID, meta.OrgID, meta.ID)
}

func (a *App) ereportGetInstallerFileHandler(w http.ResponseWriter, r *http.Request) {
	user := a.requireEreportUser(w, r)
	if user == nil {
		return
	}
	meta, _, ok := a.ownerLoadReport(w, r, user)
	if !ok {
		return
	}
	a.serveEreportInstaller(w, r, user.ID, meta.OrgID, meta.ID, user.ID)
}

func (a *App) ereportPostInstallerHandler(w http.ResponseWriter, r *http.Request) {
	user := a.requireEreportOwnerWrite(w, r)
	if user == nil {
		return
	}
	if user.Role != roleAdmin {
		a.auditEvent(r, "ereport_installer_upload", "denied", user.ID)
		a.writeSafeError(w, r, http.StatusForbidden, "forbidden")
		return
	}
	meta, _, ok := a.ownerLoadReport(w, r, user)
	if !ok {
		return
	}
	a.saveEreportInstaller(w, r, user.ID, meta.OrgID, meta.ID)
}

func (a *App) ereportSharedGetInstallerHandler(w http.ResponseWriter, r *http.Request) {
	user := a.requireEreportUser(w, r)
	if user == nil {
		return
	}
	if !a.requireEreportEntitled(w, r, user) {
		return
	}
	orgID := r.PathValue("orgId")
	reportID := r.PathValue("reportId")
	share, _, _, ok := a.findShareForMember(user.ID, orgID, reportID)
	if !ok {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	a.writeInstallerState(w, r, share.OwnerUserID, orgID, reportID)
}

func (a *App) ereportSharedGetInstallerFileHandler(w http.ResponseWriter, r *http.Request) {
	user := a.requireEreportUser(w, r)
	if user == nil {
		return
	}
	if !a.requireEreportEntitled(w, r, user) {
		return
	}
	orgID := r.PathValue("orgId")
	reportID := r.PathValue("reportId")
	share, _, _, ok := a.findShareForMember(user.ID, orgID, reportID)
	if !ok {
		a.writeSafeError(w, r, http.StatusForbidden, "forbidden")
		return
	}
	a.serveEreportInstaller(w, r, share.OwnerUserID, orgID, reportID, user.ID)
}

func (a *App) ereportInviteGetInstallerHandler(w http.ResponseWriter, r *http.Request) {
	inv := a.requireInviteSession(w, r)
	if inv == nil {
		return
	}
	reportID := r.PathValue("reportId")
	if !a.inviteCovers(*inv, inv.OrgID, reportID) {
		a.writeSafeError(w, r, http.StatusForbidden, "forbidden")
		return
	}
	if _, _, err := a.ereport.loadReport(inv.OwnerUserID, inv.OrgID, reportID); err != nil {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	a.writeInstallerState(w, r, inv.OwnerUserID, inv.OrgID, reportID)
}

func (a *App) ereportInviteGetInstallerFileHandler(w http.ResponseWriter, r *http.Request) {
	inv := a.requireInviteSession(w, r)
	if inv == nil {
		return
	}
	reportID := r.PathValue("reportId")
	if !a.inviteCovers(*inv, inv.OrgID, reportID) {
		a.writeSafeError(w, r, http.StatusForbidden, "forbidden")
		return
	}
	a.serveEreportInstaller(w, r, inv.OwnerUserID, inv.OrgID, reportID, inv.OwnerUserID)
}
