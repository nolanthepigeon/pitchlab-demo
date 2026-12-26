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
