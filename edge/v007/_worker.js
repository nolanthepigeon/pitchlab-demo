// New clubs only. Resolve a club in the requested side of a numbered 500
// fixture, never a URL supplied by the browser. Only return raster images.
const fixtureCrestRoute = /^\/teams\/fixture\/([1-9][0-9]{0,9})\/(home|away)\.png$/;
async function crestFetch(url, limit) {
  const res = await fetch(url, {
    redirect:"manual", signal:AbortSignal.timeout(6500),
    headers:{"User-Agent":"WenyinLocal/1.0","Accept":url.endsWith(".png")?"image/*":"text/html"},
    cf:{cacheEverything:true,cacheTtlByStatus:{"200-299":url.endsWith(".png")?86400:120,"400-599":0}}
  });
  if (!res.ok || !res.body || Number(res.headers.get("content-length")) > limit) throw Error();
  const reader = res.body.getReader(), parts = [];
  let total = 0;
  while (true) {
    const {done,value} = await reader.read();
    if (done) break;
    if ((total += value.length) > limit) { await reader.cancel(); throw Error(); }
    parts.push(value);
  }
  return new Uint8Array(await new Blob(parts).arrayBuffer());
}
async function listedClubs(fid) {
  const data = await crestFetch("https://live.500star.com/", 2000000);
  const html = new TextDecoder().decode(data);
  const rows = [...html.matchAll(/<tr\b[^>]*\bfid="([0-9]+)"[^>]*>[\s\S]*?<\/tr>/gi)].filter(r=>r[1]===fid);
  if (rows.length!==1) return null;
  const links = [...rows[0][0].matchAll(/href="(?:https:)?\/\/liansai\.500\.com\/team\/([1-9][0-9]{0,9})\/"/g)];
  if (links.length!==2 || links[0][1]===links[1][1]) return null;
  return new Map([["home",links[0][1]],["away",links[1][1]]]);
}
async function matchClubs(fid) {
    const bytes = await crestFetch("https://odds.500.com/fenxi/shuju-"+fid+".shtml", 1500000);
    const page = new TextDecoder().decode(bytes);
    if (!page.includes("shuju-"+fid+".shtml")) return null;
    const badges = new Map();
    for (const m of page.matchAll(/--shuju-(home|away)-crest:\s*url\((?:https?:)?\/\/odds\.500(?:star)?\.com\/static\/soccerdata\/images\/TeamPic\/teamsignnew_([1-9][0-9]{0,9})\.png\)/g)) {
      if (badges.has(m[1])) return null;
      badges.set(m[1],m[2]);
    }
    if (badges.size!==2 || badges.get("home")===badges.get("away")) return null;
    return badges;
}
async function fixtureCrest(fid, side, method) {
  const absent = (status=404) => new Response(null,{status,headers:{"Cache-Control":"no-store"}});
  try {
    const badges = await listedClubs(fid).catch(()=>null) || await matchClubs(fid);
    if (!badges) return absent();
    const path="/static/soccerdata/images/TeamPic/teamsignnew_"+badges.get(side)+".png";
    const img = await crestFetch("https://liansai.500.com"+path, 900000)
       .catch(()=>crestFetch("https://odds.500.com"+path,900000));
    const sig = String.fromCharCode(...img.subarray(0,12));
    const type = sig.startsWith("\x89PNG\r\n\x1a\n") ? "image/png" :
      sig.startsWith("RIFF") && sig.endsWith("WEBP") ? "image/webp" : null;
    if (!type || img.length<32) return absent();
    return new Response(method==="HEAD"?null:img,{headers:{
      "Content-Type":type, "Cache-Control":"public, max-age=86400",
      "X-Content-Type-Options":"nosniff", "Cross-Origin-Resource-Policy":"same-origin"
    }});
  } catch { return absent(502); }
}

// Only the deploy-specific backend can receive the Pages secret and session cookies.
const backend = "https://v007.internal";
const host = "wenyin-v007-216354.pages.dev";
// The invitation lives in a URL fragment. Do not log it, put it into a
// request URL, or expose it to the application and its history.
const entryScript = `
(async () => {
  const token = location.hash.slice(1);
  history.replaceState(null, "", "/sms-test");
  const message = document.querySelector("main");
  try {
    if (/^[A-Za-z0-9_-]{43}$/.test(token)) {
      const result = await fetch("/api/test-sms-entry", {
        method:"POST", credentials:"same-origin", redirect:"error",
        headers:{"Content-Type":"text/plain"}, body:token, cache:"no-store"
      });
      if (result.ok && (await result.json()).ok) {
        location.replace("/#home");
        return;
      }
      if (result.status !== 403) throw new Error();
    }
    message.textContent = "请打开完整的私密验证码测试链接。";
  } catch {
    message.textContent = "测试服务暂时无法连接，请稍后重新打开原链接。";
  }
})();`;
function smsEntry(js) {
  const html = '<!doctype html><html lang="zh-CN"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>V007 仅供测试</title><main>正在打开测试站…</main><script src="/sms-test.js"></script></html>';
  return new Response(js ? entryScript : html, {headers:{
    "Content-Type": (js ? "text/javascript" : "text/html")+"; charset=utf-8",
    "Content-Security-Policy":"default-src 'none'; script-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'",
    "Cache-Control":"private, no-store", "Referrer-Policy":"no-referrer",
    "X-Robots-Tag":"noindex, nofollow", "X-Content-Type-Options":"nosniff"
  }});
}
const unavailable = () => Response.json(
  {ok:false, msg:"V007 测试服务暂时离线，请稍后重试"},
  {status:503, headers:{"Cache-Control":"no-store"}}
);
export default {
  async fetch(request, env) {
    const url = new URL(request.url);
    if (url.hostname !== host) {
      return Response.redirect("https://" + host + url.pathname + url.search, 302);
    }
    if (!url.pathname.startsWith("/api/")) {
      if (!["GET","HEAD"].includes(request.method)) return new Response(null,{status:405});
      if (url.pathname === "/sms-test" || url.pathname === "/sms-test.js")
        return smsEntry(url.pathname.endsWith(".js"));
      const crest = fixtureCrestRoute.exec(url.pathname);
      if (crest) return fixtureCrest(crest[1], crest[2], request.method);
      const asset = await env.ASSETS.fetch(request);
      const headers = new Headers(asset.headers);
      headers.set("X-Robots-Tag", "noindex, nofollow");
      headers.set("Referrer-Policy", "no-referrer");
      headers.set("X-Content-Type-Options", "nosniff");
      headers.set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; object-src 'none'; frame-ancestors 'none'; form-action 'none'; base-uri 'none'");
      if (url.pathname === "/" || /\.(html|js|css)$/.test(url.pathname)) headers.set("Cache-Control","no-cache");
      return new Response(asset.body,{status:asset.status, headers});
    }
    if (!env.V007_ORIGIN_KEY) return unavailable();
    if (url.pathname === "/api/test-sms-entry" &&
        (request.method !== "POST" || request.headers.get("origin") !== url.origin))
      return new Response(null,{status:403});
    if (!["GET","POST","PUT"].includes(request.method)) return new Response(null,{status:405});
    if (request.headers.has("origin") && request.headers.get("origin") !== url.origin)
      return new Response(null,{status:403});
    if (request.method !== "GET" && request.headers.get("sec-fetch-site") === "cross-site")
      return new Response(null,{status:403});
    if (!/^\/api\/[\w/-]+$/.test(url.pathname)) return new Response(null,{status:404});
    const headers = new Headers({"X-WY-Origin":env.V007_ORIGIN_KEY, "Accept":"application/json"});
    for (const name of ["Cookie","Content-Type"]) {
      const value = request.headers.get(name);
      if (value) headers.set(name, value);
    }
    if (Number(request.headers.get("Content-Length")) > 32768) return new Response(null,{status:413});
    let body;
    if (request.method !== "GET") {
      if (request.body && !request.headers.has("Content-Length")) return new Response(null,{status:411});
      body = await request.arrayBuffer();
      if (body.byteLength>32768) return new Response(null,{status:413});
    }
    try {
      const reply = await env.V007_API.fetch(backend+url.pathname+url.search, {
        method:request.method,headers,body,redirect:"manual",cache:"no-store"
      });
      if (!reply.headers.get("Content-Type")?.includes("application/json")) return unavailable();
      const responseHeaders = new Headers({
        "Content-Type":"application/json; charset=utf-8",
        "Cache-Control":"no-store, private",
        "X-Content-Type-Options":"nosniff",
        "X-Robots-Tag":"noindex"
      });
      for (const cookie of reply.headers.getAll("Set-Cookie")) {
        if (/^wy_(local_session|local_sms|test)=/.test(cookie)) responseHeaders.append("Set-Cookie",cookie);
      }
      return new Response(reply.body,{status:reply.status,headers:responseHeaders});
    } catch {
      return unavailable();
    }
  }
};
