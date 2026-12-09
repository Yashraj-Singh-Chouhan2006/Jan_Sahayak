import fs from "node:fs";
import http from "node:http";
import path from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const SIM_HTML_PATH = path.join(__dirname, "pmkisan-stage2.html");
const JANSAMARTH_SIM_HTML_PATH = path.join(__dirname, "jansamarth-sim.html");

/**
 * Starts a clean local HTTP server serving the simulated PM-KISAN Stage 2 portal
 * and the synthetic JanSamarth multi-scheme adaptive form harness.
 */
export async function startStage2SimServer(port = 0) {
  const html = fs.readFileSync(SIM_HTML_PATH, "utf8");
  const jsHtml = fs.existsSync(JANSAMARTH_SIM_HTML_PATH) ? fs.readFileSync(JANSAMARTH_SIM_HTML_PATH, "utf8") : "";

  const server = http.createServer((req, res) => {
    const reqUrl = new URL(req.url || "/", "http://127.0.0.1");
    if (reqUrl.pathname === "/health") {
      res.writeHead(200, { "Content-Type": "application/json; charset=utf-8" });
      res.end(JSON.stringify({ ok: true, mode: "local_pmkisan_stage2_simulation", jansamarth_sim: Boolean(jsHtml) }));
      return;
    }
    if (reqUrl.pathname === "/jansamarth-sim.html" && jsHtml) {
      res.writeHead(200, { "Content-Type": "text/html; charset=utf-8" });
      res.end(jsHtml);
      return;
    }
    if (reqUrl.pathname === "/" || reqUrl.pathname === "/pmkisan-stage2-sim.html") {
      res.writeHead(200, { "Content-Type": "text/html; charset=utf-8" });
      res.end(html);
      return;
    }
    res.writeHead(404, { "Content-Type": "text/plain; charset=utf-8" });
    res.end("Not found");
  });

  await new Promise((resolve) => server.listen(port, "127.0.0.1", resolve));
  const addr = server.address();
  return {
    url: `http://127.0.0.1:${addr.port}/pmkisan-stage2-sim.html`,
    localhostUrl: `http://localhost:${addr.port}/pmkisan-stage2-sim.html`,
    janSamarthUrl: `http://127.0.0.1:${addr.port}/jansamarth-sim.html`,
    janSamarthLocalhostUrl: `http://localhost:${addr.port}/jansamarth-sim.html`,
    port: addr.port,
    close: () => new Promise((resolve) => server.close(resolve)),
  };
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  const port = Number(process.env.PMKISAN_SIM_PORT || 4173);
  const srv = await startStage2SimServer(port);
  console.log(`[PM-KISAN Stage 2 Local Simulation] Listening at ${srv.url}`);
  console.log("[PM-KISAN Stage 2 Local Simulation] Press Ctrl+C to stop.");
}
