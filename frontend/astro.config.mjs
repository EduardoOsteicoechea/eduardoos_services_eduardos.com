import { defineConfig } from "astro/config";
import react from "@astrojs/react";
import sitemap from "@astrojs/sitemap";
import { createDevProxyConfig } from "./dev-proxy.mjs";

function homeworkEditorRewrite() {
  const rewrite = (url) => {
    const path = url.split("?")[0];
    if (!/^\/homeschoolvzla\/actividades\/editor\/[^/]+\/[^/]+\/[^/]+\/?$/.test(path)) return null;
    const query = url.includes("?") ? url.slice(url.indexOf("?")) : "";
    return `/homeschoolvzla/actividades/editor${query}`;
  };
  const attach = (server) => {
    server.middlewares.use((req, _res, next) => {
      if (req.url) {
        const nextUrl = rewrite(req.url);
        if (nextUrl) req.url = nextUrl;
      }
      next();
    });
  };
  return {
    name: "homework-editor-rewrite",
    configureServer: attach,
    configurePreviewServer: attach,
  };
}

const devProxy = createDevProxyConfig({
  port: 4321,
  productionApi: "https://eduardoos.com",
});

export default defineConfig({
  site: "https://eduardoos.com",
  output: "static",
  trailingSlash: "never",
  integrations: [
    react(),
    sitemap({
      filter: (page) =>
        !page.includes("/session") &&
        !page.includes("/admin") &&
        !page.includes("/diagnostics") &&
        !page.includes("/articles") &&
        !page.includes("/ereport") &&
        !page.includes("/scrib") &&
        !page.includes("/homescool") &&
        !page.includes("/eoschool") &&
        !page.includes("/homeschool") &&
        !page.includes("/homeschoolvzla") &&
        !page.includes("/documents/pamphlet") &&
        !page.includes("/evoice") &&
        !page.includes("/eeyes") &&
        !page.includes("/ebim") &&
        !page.includes("/emusic") &&
        !page.includes("/eapi") &&
        !page.includes("/eoproject") &&
        !page.includes("/publisher") &&
        !page.includes("/payments") &&
        !page.includes("/dashboard/latin") &&
        !page.includes("calvins-institutes"),
    }),
  ],
  server: {
    port: devProxy.port,
    host: "127.0.0.1",
    strictPort: true,
  },
  vite: {
    plugins: [...devProxy.vitePlugins, homeworkEditorRewrite()],
    server: {
      proxy: devProxy.proxy,
    },
  },
});
