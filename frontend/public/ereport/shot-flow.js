/**
 * Bug-button choice, fullscreen screenshot editor (crop + draw), then title
 * and optional description. Loaded by the eduardoos.com shell and by embed.js.
 */
(function (global) {
  "use strict";

  var STYLE_ID = "eos-shot-flow-style";

  function isSpanish() {
    try {
      return document.documentElement.lang.indexOf("es") === 0;
    } catch (e) {
      return false;
    }
  }

  function t(en, es) {
    return isSpanish() ? es : en;
  }

  function ensureStyle() {
    if (document.getElementById(STYLE_ID)) return;
    var style = document.createElement("style");
    style.id = STYLE_ID;
    style.textContent = [
      "[data-eos-shot]{position:fixed;inset:0;z-index:calc(var(--z-modal, 40) - 1);display:flex;align-items:center;justify-content:center;gap:0.5rem;padding:1rem;box-sizing:border-box;background:color-mix(in srgb, var(--color-bg, #121212) 55%, transparent);color:var(--color-text, #f5f5f5);font-family:var(--font-family, sans-serif);}",
      "[data-eos-shot-editor]{flex-direction:column;align-items:stretch;justify-content:flex-start;padding:0;background:var(--color-bg, #121212);}",
      ".eos-shot-card{display:flex;flex-direction:column;gap:0.5rem;width:min(22rem, calc(var(--shell-viewport-width, 30rem) - 2rem));padding:1rem;border:0.0625rem solid var(--color-border, #333);border-radius:0.25rem;background:var(--color-bg, #121212);}",
      ".eos-shot-card h2,.eos-shot-bar h2{margin:0;font-size:1.25rem;font-weight:600;}",
      ".eos-shot-actions{display:flex;flex-wrap:wrap;gap:0.5rem;}",
      ".eos-shot-actions button,.eos-shot-bar button,.eos-shot-form button{height:2.5rem;padding:0.5rem 0.75rem;font-size:1rem;font-family:inherit;border:0.0625rem solid var(--color-border, #333);border-radius:0.25rem;background:var(--color-surface, #1c1c1c);color:var(--color-text, #f5f5f5);cursor:pointer;}",
      ".eos-shot-actions button[aria-pressed='true'],.eos-shot-bar button[aria-pressed='true']{background:var(--color-text, #f5f5f5);color:var(--color-bg, #121212);}",
      ".eos-shot-bar{display:flex;flex-wrap:wrap;align-items:center;gap:0.5rem;padding:0.5rem;border-bottom:0.0625rem solid var(--color-border, #333);}",
      ".eos-shot-stage{flex:1;min-height:0;display:flex;align-items:center;justify-content:center;padding:0.5rem;overflow:auto;}",
      ".eos-shot-stack{display:grid;touch-action:none;}",
      ".eos-shot-stack canvas{grid-area:1 / 1;}",
      ".eos-shot-form{display:flex;flex-direction:column;gap:0.5rem;}",
      ".eos-shot-form label{display:flex;flex-direction:column;gap:0.5rem;font-size:0.875rem;}",
      ".eos-shot-form input,.eos-shot-form textarea{font:inherit;font-size:1rem;color:var(--color-text, #f5f5f5);background:var(--color-bg, #121212);border:0.0625rem solid var(--color-border, #333);border-radius:0.25rem;padding:0.5rem 0.75rem;}",
      ".eos-shot-form input{height:2.5rem;}",
      ".eos-shot-form textarea{min-height:5rem;}",
      ".eos-shot-status{margin:0;font-size:0.875rem;color:var(--color-muted, #aaa);}",
    ].join("");
    document.head.appendChild(style);
  }

  function closeRoot(root) {
    if (root && root.parentNode) root.parentNode.removeChild(root);
  }

  function onEscape(root, fn) {
    function handler(ev) {
      if (ev.key !== "Escape") return;
      ev.preventDefault();
      ev.stopPropagation();
      document.removeEventListener("keydown", handler, true);
      fn();
    }
    document.addEventListener("keydown", handler, true);
    root.addEventListener("eos-shot-close", function () {
      document.removeEventListener("keydown", handler, true);
    });
  }

  function openChoice(opts) {
    ensureStyle();
    var existing = document.querySelector("[data-eos-shot-choice]");
    if (existing) closeRoot(existing);
    var root = document.createElement("div");
    root.setAttribute("data-eos-shot", "");
    root.setAttribute("data-eos-shot-choice", "");
    root.setAttribute("role", "dialog");
    root.setAttribute("aria-modal", "true");
    root.setAttribute("aria-label", t("Report an issue", "Reportar una incidencia"));
    var card = document.createElement("div");
    card.className = "eos-shot-card";
    var title = document.createElement("h2");
    title.textContent = t("Report an issue", "Reportar una incidencia");
    var actions = document.createElement("div");
    actions.className = "eos-shot-actions";
    var details = document.createElement("button");
    details.type = "button";
    details.setAttribute("data-eos-shot-details", "");
    details.textContent = t("Details", "Detalles");
    var shot = document.createElement("button");
    shot.type = "button";
    shot.setAttribute("data-eos-shot-screenshot", "");
    shot.textContent = t("Screenshot", "Captura");
    var cancel = document.createElement("button");
    cancel.type = "button";
    cancel.textContent = t("Cancel", "Cancelar");
    actions.append(details, shot, cancel);
    card.append(title, actions);
    root.append(card);
    document.body.append(root);
    function finish(kind) {
      closeRoot(root);
      root.dispatchEvent(new Event("eos-shot-close"));
      if (kind === "details" && opts && typeof opts.onDetails === "function") opts.onDetails();
      if (kind === "screenshot" && opts && typeof opts.onScreenshot === "function") opts.onScreenshot();
    }
    details.addEventListener("click", function () {
      finish("details");
    });
    shot.addEventListener("click", function () {
      finish("screenshot");
    });
    cancel.addEventListener("click", function () {
      finish("");
    });
    root.addEventListener("click", function (ev) {
      if (ev.target === root) finish("");
    });
    onEscape(root, function () {
      finish("");
    });
    details.focus();
  }

  function canvasPoint(canvas, ev) {
    var rect = canvas.getBoundingClientRect();
    var scaleX = rect.width > 0 ? canvas.width / rect.width : 1;
    var scaleY = rect.height > 0 ? canvas.height / rect.height : 1;
    return {
      x: (ev.clientX - rect.left) * scaleX,
      y: (ev.clientY - rect.top) * scaleY,
    };
  }

  function fitStack(stack, paint, overlay) {
    var stage = stack.parentElement;
    if (!stage) return;
    var rootPx = parseFloat(getComputedStyle(document.documentElement).fontSize) || 16;
    var maxW = stage.clientWidth;
    var maxH = stage.clientHeight;
    if (maxW < 1 || maxH < 1) return;
    var scale = Math.min(maxW / paint.width, maxH / paint.height);
    if (!isFinite(scale) || scale <= 0) scale = 1;
    var cssW = (paint.width * scale) / rootPx;
    var cssH = (paint.height * scale) / rootPx;
    stack.style.width = cssW + "rem";
    stack.style.height = cssH + "rem";
    paint.style.width = cssW + "rem";
    paint.style.height = cssH + "rem";
    overlay.style.width = cssW + "rem";
    overlay.style.height = cssH + "rem";
  }

  function editBlob(blob, opts) {
    ensureStyle();
    var url = URL.createObjectURL(blob);
    var image = new Image();
    image.onload = function () {
      URL.revokeObjectURL(url);
      mountEditor(image, opts || {});
    };
    image.onerror = function () {
      URL.revokeObjectURL(url);
      if (opts && typeof opts.onCancel === "function") opts.onCancel();
    };
    image.src = url;
  }

  function mountEditor(image, opts) {
    var root = document.createElement("div");
    root.setAttribute("data-eos-shot", "");
    root.setAttribute("data-eos-shot-editor", "");
    root.setAttribute("role", "dialog");
    root.setAttribute("aria-modal", "true");
    root.setAttribute("aria-label", t("Edit screenshot", "Editar captura"));

    var bar = document.createElement("div");
    bar.className = "eos-shot-bar";
    var heading = document.createElement("h2");
    heading.textContent = t("Edit screenshot", "Editar captura");
    var cropBtn = document.createElement("button");
    cropBtn.type = "button";
    cropBtn.textContent = t("Crop", "Recortar");
    var drawBtn = document.createElement("button");
    drawBtn.type = "button";
    drawBtn.textContent = t("Draw", "Dibujar");
    var applyBtn = document.createElement("button");
    applyBtn.type = "button";
    applyBtn.textContent = t("Apply crop", "Aplicar recorte");
    applyBtn.hidden = true;
    var undoBtn = document.createElement("button");
    undoBtn.type = "button";
    undoBtn.textContent = t("Undo", "Deshacer");
    var doneBtn = document.createElement("button");
    doneBtn.type = "button";
    doneBtn.textContent = t("Done", "Listo");
    var closeBtn = document.createElement("button");
    closeBtn.type = "button";
    closeBtn.textContent = t("Close", "Cerrar");
    bar.append(heading, cropBtn, drawBtn, applyBtn, undoBtn, doneBtn, closeBtn);

    var stage = document.createElement("div");
    stage.className = "eos-shot-stage";
    var stack = document.createElement("div");
    stack.className = "eos-shot-stack";
    var paint = document.createElement("canvas");
    var overlay = document.createElement("canvas");
    paint.width = image.naturalWidth || image.width;
    paint.height = image.naturalHeight || image.height;
    overlay.width = paint.width;
    overlay.height = paint.height;
    var ctx = paint.getContext("2d");
    var octx = overlay.getContext("2d");
    if (ctx) ctx.drawImage(image, 0, 0);
    stack.append(paint, overlay);
    stage.append(stack);
    root.append(bar, stage);
    document.body.append(root);

    var tool = "draw";
    var history = [];
    var crop = null;
    var drawing = false;
    var cropStart = null;

    function setTool(next) {
      tool = next;
      cropBtn.setAttribute("aria-pressed", next === "crop" ? "true" : "false");
      drawBtn.setAttribute("aria-pressed", next === "draw" ? "true" : "false");
      applyBtn.hidden = next !== "crop";
      if (next !== "crop") {
        crop = null;
        cropStart = null;
        paintOverlay();
      }
    }

    function paintOverlay() {
      if (!octx) return;
      octx.clearRect(0, 0, overlay.width, overlay.height);
      if (!crop || crop.w === 0 || crop.h === 0) return;
      octx.save();
      octx.strokeStyle = "#ffffff";
      octx.lineWidth = Math.max(2, paint.width / 400);
      octx.setLineDash([8, 6]);
      octx.strokeRect(crop.x, crop.y, crop.w, crop.h);
      octx.restore();
    }

    function pushHistory() {
      if (!ctx) return;
      history.push({
        w: paint.width,
        h: paint.height,
        data: ctx.getImageData(0, 0, paint.width, paint.height),
      });
      if (history.length > 8) history.shift();
    }

    function fit() {
      fitStack(stack, paint, overlay);
    }

    function resizeBoth(w, h) {
      paint.width = w;
      paint.height = h;
      overlay.width = w;
      overlay.height = h;
      fit();
    }

    setTool("draw");
    fit();
    var onResize = function () {
      fit();
    };
    window.addEventListener("resize", onResize);

    function teardown() {
      window.removeEventListener("resize", onResize);
      closeRoot(root);
      root.dispatchEvent(new Event("eos-shot-close"));
    }

    cropBtn.addEventListener("click", function () {
      setTool("crop");
    });
    drawBtn.addEventListener("click", function () {
      setTool("draw");
    });
    undoBtn.addEventListener("click", function () {
      var prev = history.pop();
      if (!prev || !ctx) return;
      resizeBoth(prev.w, prev.h);
      ctx.putImageData(prev.data, 0, 0);
      crop = null;
      paintOverlay();
    });
    applyBtn.addEventListener("click", function () {
      if (!crop || !ctx) return;
      var x = Math.round(Math.min(crop.x, crop.x + crop.w));
      var y = Math.round(Math.min(crop.y, crop.y + crop.h));
      var w = Math.round(Math.abs(crop.w));
      var h = Math.round(Math.abs(crop.h));
      if (w < 4 || h < 4) return;
      x = Math.max(0, Math.min(x, paint.width - 1));
      y = Math.max(0, Math.min(y, paint.height - 1));
      w = Math.min(w, paint.width - x);
      h = Math.min(h, paint.height - y);
      pushHistory();
      var slice = ctx.getImageData(x, y, w, h);
      resizeBoth(w, h);
      ctx.putImageData(slice, 0, 0);
      crop = null;
      paintOverlay();
    });

    overlay.addEventListener("pointerdown", function (ev) {
      if (!ctx) return;
      overlay.setPointerCapture(ev.pointerId);
      var p = canvasPoint(overlay, ev);
      if (tool === "draw") {
        pushHistory();
        drawing = true;
        ctx.strokeStyle = "#dc2626";
        ctx.lineWidth = Math.max(2, paint.width / 240);
        ctx.lineCap = "round";
        ctx.lineJoin = "round";
        ctx.beginPath();
        ctx.moveTo(p.x, p.y);
        ctx.lineTo(p.x + 0.01, p.y + 0.01);
        ctx.stroke();
        return;
      }
      cropStart = p;
      crop = { x: p.x, y: p.y, w: 0, h: 0 };
      paintOverlay();
    });
    overlay.addEventListener("pointermove", function (ev) {
      if (!ctx) return;
      var p = canvasPoint(overlay, ev);
      if (tool === "draw" && drawing) {
        ctx.lineTo(p.x, p.y);
        ctx.stroke();
        return;
      }
      if (tool === "crop" && cropStart) {
        crop = { x: cropStart.x, y: cropStart.y, w: p.x - cropStart.x, h: p.y - cropStart.y };
        paintOverlay();
      }
    });
    function endPointer() {
      drawing = false;
      cropStart = null;
    }
    overlay.addEventListener("pointerup", endPointer);
    overlay.addEventListener("pointercancel", endPointer);

    function finish(blob) {
      teardown();
      if (blob && opts.onDone) opts.onDone(blob);
      else if (opts.onCancel) opts.onCancel();
    }

    closeBtn.addEventListener("click", function () {
      finish(null);
    });
    doneBtn.addEventListener("click", function () {
      if (!paint.toBlob) {
        finish(null);
        return;
      }
      paint.toBlob(function (blob) {
        finish(blob);
      }, "image/png");
    });
    onEscape(root, function () {
      finish(null);
    });
    drawBtn.focus();
  }

  function askIssueText(opts) {
    ensureStyle();
    var root = document.createElement("div");
    root.setAttribute("data-eos-shot", "");
    root.setAttribute("data-eos-shot-form", "");
    root.setAttribute("role", "dialog");
    root.setAttribute("aria-modal", "true");
    root.setAttribute("aria-label", t("Issue title", "Título de la incidencia"));
    var card = document.createElement("div");
    card.className = "eos-shot-card eos-shot-form";
    var title = document.createElement("h2");
    title.textContent = t("Title", "Título");
    var label = document.createElement("label");
    label.textContent = t("Title", "Título");
    var input = document.createElement("input");
    input.type = "text";
    input.maxLength = 200;
    input.required = true;
    input.setAttribute("data-eos-shot-title", "");
    input.setAttribute("aria-label", t("Title", "Título"));
    label.append(input);
    var addDesc = document.createElement("button");
    addDesc.type = "button";
    addDesc.setAttribute("data-eos-shot-add-desc", "");
    addDesc.textContent = t("Add description", "Añadir descripción");
    addDesc.hidden = true;
    var descWrap = document.createElement("label");
    descWrap.setAttribute("data-eos-shot-desc-wrap", "");
    descWrap.hidden = true;
    descWrap.textContent = t("Description", "Descripción");
    var desc = document.createElement("textarea");
    desc.maxLength = 4000;
    desc.setAttribute("data-eos-shot-desc", "");
    desc.setAttribute("aria-label", t("Description", "Descripción"));
    descWrap.append(desc);
    var save = document.createElement("button");
    save.type = "button";
    save.setAttribute("data-eos-shot-save", "");
    save.textContent = t("Save issue", "Guardar incidencia");
    save.disabled = true;
    var cancel = document.createElement("button");
    cancel.type = "button";
    cancel.textContent = t("Cancel", "Cancelar");
    var status = document.createElement("p");
    status.className = "eos-shot-status";
    status.setAttribute("data-eos-shot-status", "");
    card.append(title, label, addDesc, descWrap, save, cancel, status);
    root.append(card);
    document.body.append(root);

    function syncTitle() {
      var has = input.value.trim().length > 0;
      save.disabled = !has;
      if (!descWrap.hidden) return;
      addDesc.hidden = !has;
    }
    input.addEventListener("input", syncTitle);
    addDesc.addEventListener("click", function () {
      addDesc.hidden = true;
      descWrap.hidden = false;
      desc.focus();
    });
    function finish() {
      closeRoot(root);
      root.dispatchEvent(new Event("eos-shot-close"));
    }
    cancel.addEventListener("click", finish);
    root.addEventListener("click", function (ev) {
      if (ev.target === root) finish();
    });
    onEscape(root, finish);
    save.addEventListener("click", function () {
      var nombre = input.value.trim();
      if (!nombre) return;
      var incidencia = descWrap.hidden ? "" : desc.value.trim();
      save.disabled = true;
      status.textContent = t("Saving…", "Guardando…");
      Promise.resolve()
        .then(function () {
          return opts && opts.onSave ? opts.onSave({ title: nombre, description: incidencia }) : null;
        })
        .then(function () {
          finish();
        })
        .catch(function (err) {
          save.disabled = false;
          status.textContent = (err && err.message) || t("Could not save issue.", "No se pudo guardar la incidencia.");
        });
    });
    input.focus();
  }

  global.EduardoOSEreportShot = {
    openChoice: openChoice,
    editBlob: editBlob,
    askIssueText: askIssueText,
  };
})(typeof window !== "undefined" ? window : globalThis);
