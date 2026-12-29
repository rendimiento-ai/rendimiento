import { spawn } from "node:child_process";
import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { createServer } from "node:http";
import type { AddressInfo } from "node:net";
import { test, expect } from "@playwright/test";

// The explorer's own browser (internal/explora/explorar.js) against a small shop that writes down whatever it is sent.
// In the published site it only looks (Ruta 409): that is kept by the browser, not by what the agent decides.
const PAGINA = `<!doctype html><title>Tienda</title><h1>Tienda</h1>
<form action="/buscar"><label>Buscar <input type="search" name="q"></label><button>Buscar</button></form>
<label>Orden <select id="orden"><option>Precio</option><option>Nombre</option></select></label>
<form method="post" action="/comprar"><label>Cantidad <input type="number" name="n" value="1"></label><button>Comprar</button></form>
<form action="/suscribir"><label>Correo <input type="email" name="correo"></label><button>Suscribir</button></form>
<button onclick="fetch('/api/voto',{method:'POST',body:'1'}).catch(()=>{})">Votar</button>
<button onclick="navigator.sendBeacon('/api/faro','1')">Faro</button>
<button onclick="s.send('hola')">Platicar</button>
<button onclick="if(confirm('¿Borrar todo?'))fetch('/api/borrar?si=1')">Borrar</button>
<p id="dice">sin noticias</p><script>const s=new WebSocket(location.origin.replace('http','ws')+'/vivo');s.onmessage=e=>dice.textContent=e.data</script>`;

type Pagina = { path: string; title: string; text: string; news: string[]; error?: string };

async function abrir(soloMirar: boolean) {
  const llegó: string[] = [];
  const tienda = createServer((q, r) => { llegó.push(`${q.method} ${q.url}`); r.setHeader("content-type", "text/html; charset=utf-8"); r.end(PAGINA); });
  tienda.on("upgrade", (q, s) => {
    const acepta = createHash("sha1").update(q.headers["sec-websocket-key"] + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11").digest("base64");
    s.write(`HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: ${acepta}\r\n\r\n`);
    const dice = Buffer.from("precio 42");
    s.write(Buffer.concat([Buffer.from([0x81, dice.length]), dice]));
    s.on("data", (d: Buffer) => { if ((d[0] & 15) === 1) llegó.push("SOCKET"); });
    s.on("error", () => {});
  });
  await new Promise<void>((ok) => tienda.listen(0, "127.0.0.1", ok));
  const libre = createServer();
  await new Promise<void>((ok) => libre.listen(0, "127.0.0.1", ok));
  const puerto = (libre.address() as AddressInfo).port;
  await new Promise((ok) => libre.close(ok));
  const programa = readFileSync(new URL("../../internal/explora/explorar.js", import.meta.url), "utf8");
  const nav = spawn(process.execPath, ["-e", programa], { stdio: ["ignore", "pipe", "pipe"], env: { ...process.env, BASE_URL: `http://127.0.0.1:${(tienda.address() as AddressInfo).port}`,
    EXPLORA_LLAVE: "llave", EXPLORA_PUERTO: String(puerto), ...(soloMirar ? { EXPLORA_SOLO_MIRAR: "1" } : {}) } });
  let salida = "";
  nav.stdout.on("data", (d) => { salida += d; });
  nav.stderr.on("data", (d) => { salida += d; });
  await expect.poll(() => salida, { timeout: 30000 }).toContain("@@listo");
  const haz = async (a: object): Promise<Pagina> => (await fetch(`http://127.0.0.1:${puerto}`, { method: "POST", headers: { "x-explora": "llave" }, body: JSON.stringify(a) })).json();
  const ref = (p: Pagina, nombre: string) => Number(new RegExp(`\\[(\\d+)\\] [a-z ]+ "${nombre}"`).exec(p.text)?.[1]);
  const cerrar = async () => { await haz({ action: "end" }).catch(() => {}); nav.kill(); tienda.closeAllConnections(); tienda.close(); };
  return { llegó, haz, ref, cerrar };
}

test("in the published site the explorer's browser sends nothing, whatever it presses", async ({}, info) => {
  test.skip(info.project.name === "es", "it has no words of the interface");
  test.setTimeout(120_000);
  const { llegó, haz, ref, cerrar } = await abrir(true);
  try {
    let p = await haz({ action: "open", path: "/" });
    expect(p.title).toBe("Tienda");
    await expect.poll(async () => (await haz({ action: "look" })).text, { message: "what the server says by itself is read" }).toContain("precio 42");

    for (const boton of ["Comprar", "Votar", "Faro", "Platicar", "Borrar"]) {
      p = await haz({ action: "open", path: "/" });
      p = await haz({ action: "press", ref: ref(p, boton) });
      expect(p.error, boton).toBeUndefined();
      expect(p.news.join(" "), boton).toContain(boton === "Borrar" ? "closed without accepting" : "it was not sent");
    }
    p = await haz({ action: "open", path: "/" });
    expect((await haz({ action: "fill", ref: ref(p, "Correo"), text: "ana@example.com" })).error).toContain("you only look");
    expect((await haz({ action: "fill", ref: ref(p, "Cantidad"), text: "5" })).error).toContain("you only look");

    // Searching and filtering are looking.
    expect((await haz({ action: "fill", ref: ref(p, "Orden"), text: "Nombre" })).text).toContain('= "Nombre"');
    expect((await haz({ action: "fill", ref: ref(p, "Buscar"), text: "piñata" })).error).toBeUndefined();
    p = await haz({ action: "key", text: "Enter" });
    expect(p.path).toBe("/buscar?q=pi%C3%B1ata");
    expect(llegó.filter((x) => !/^GET \/(buscar\?q=pi%C3%B1ata|favicon\.ico)?$/.test(x)), "what reached the site besides reads").toEqual([]);
  } finally { await cerrar(); }
});

test("in a copy the explorer's browser does send, and accepts", async ({}, info) => {
  test.skip(info.project.name === "es", "it has no words of the interface");
  test.setTimeout(120_000);
  const { llegó, haz, ref, cerrar } = await abrir(false);
  try {
    for (const boton of ["Votar", "Platicar", "Borrar", "Comprar"]) {
      const p = await haz({ action: "open", path: "/" });
      await haz({ action: "press", ref: ref(p, boton) });
    }
    for (const x of ["POST /api/voto", "SOCKET", "GET /api/borrar?si=1", "POST /comprar"]) expect(llegó).toContain(x);
  } finally { await cerrar(); }
});
