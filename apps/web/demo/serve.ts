// 在本機看 make showcase demo 的結果，找檔案的方式和 GitHub Pages 相同：http://localhost:4173/takotable/
import { readFile } from "node:fs/promises";
import { createServer } from "node:http";
import { extname, join } from "node:path";

const out = join(import.meta.dirname, "../out");
const types: Record<string, string> = {
  ".html": "text/html; charset=utf-8", ".js": "text/javascript", ".css": "text/css", ".json": "application/json",
  ".svg": "image/svg+xml", ".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".webp": "image/webp",
  ".ico": "image/x-icon", ".woff2": "font/woff2",
};

createServer(async (request, response) => {
  // URL 已經把 .. 收掉，不會讀到 out 以外的檔案。
  const { pathname } = new URL(request.url ?? "/", "http://localhost");
  const base = "/takotable";
  if (pathname !== base && !pathname.startsWith(`${base}/`)) {
    response.writeHead(404).end("404"); // 網域的根目錄不是我們的，GitHub Pages 也找不到
    return;
  }
  const name = decodeURIComponent(pathname.slice(base.length));
  for (const file of name.endsWith("/") ? [`${name}index.html`] : [name, `${name}.html`, `${name}/index.html`]) {
    try {
      const body = await readFile(join(out, file));
      response.writeHead(200, { "content-type": types[extname(file)] ?? "application/octet-stream" }).end(body);
      return;
    } catch {
      // 試下一個
    }
  }
  response.writeHead(404).end("404");
}).listen(4173, "127.0.0.1");
