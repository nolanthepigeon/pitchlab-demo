"""Limit the V007 goal panel and net asset curve to the My drawer."""
from pathlib import Path

SCRIPT = "app.faf3b29ef307.js"
FILES = (SCRIPT, "app.css")

CSS = """
.my-account [data-my="wallet"]>.led-goal{margin:10px 0 0;grid-template-columns:repeat(3,minmax(0,1fr));overflow-wrap:anywhere}
.my-account [data-my="wallet"]>.my-assets{display:block;width:100%;height:74px;margin-top:10px}
@media (max-width:460px){
  .my-account [data-my="wallet"]>.led-goal{padding:10px 8px;gap:5px;grid-template-columns:1fr 1fr 1.25fr}
  .my-account [data-my="wallet"]>.led-goal b{font-size:13px}
}
"""

TREND = '''function accountAssetLine(user){
  const values=la(user);
  if(values.length===1)values.push(values[0]);
  let low=values[0],high=low;
  for(const value of values){
    low=Math.min(low,value);
    high=Math.max(high,value);
  }
  const points=values.map((value,index)=>{
    const x=480*index/(values.length-1);
    const y=high===low?37:68-62*(value-low)/(high-low);
    return x.toFixed(2)+","+y.toFixed(2);
  }).join(" ");
  return `<svg class="my-assets" role="img" aria-label="资产走势" viewBox="0 0 480 74" preserveAspectRatio="none"><polyline points="${points}" fill="none" stroke="var(--grn)" stroke-width="1.8" stroke-linejoin="round" vector-effect="non-scaling-stroke"/></svg>`;
}

'''


def render(name, blob):
    if name == 'app.css':
        return blob + CSS.encode()
    if name != SCRIPT:
        return blob
    text = blob.decode()
    # Derive the goal values and markup from the original ledger at build time.
    # Its independent drawer and the four original wallet cards stay untouched.
    start = text.index('function ledgerOverview(s,p=""){const a=_t(s),')
    goal = text[text.index('n=s.profile||{}',start):text.index('\n    ${p}',start)]
    assert goal.count('class="led-goal"')==1 and goal.count('${m(o)}')==1
    goal = goal.replace('${m(o)}','${m(o==="按月管理"?"按月":o)}')
    helpers = 'function accountLedgerGoal(s){const ' + goal + '`;}\n\n' + TREND
    start = text.index('function accountWallet(user){')
    stop = text.index('function accountSummary(', start)
    wallet = text[start:stop]
    assert wallet.count('return `<div class="my-stats my-wallet">')==1 and wallet.count('</div>`;')==1
    wallet = wallet.replace('return `<div','return `${accountLedgerGoal(user)}\n  <div',1)
    wallet = wallet.replace('</div>`;','</div>\n  ${accountAssetLine(user)}`;')
    text = text[:start]+helpers+wallet+text[stop:]
    title = '${accountSummary("虚拟账户")}${accountWallet(user)}'
    assert text.count(title)==1
    return text.replace(title,title.replace('虚拟账户','虚拟账本')).encode()


if __name__=='__main__':
    base=Path(__file__).resolve().parent
    stage=base.parent/'v007-my-ledger'/'WenyinLocal'/'web'
    current=base.parents[1]/'outputs'/'WenyinLocal'/'web'
    stage.mkdir(parents=True,exist_ok=True)
    for name in FILES:
        (stage/name).write_bytes(render(name,(current/name).read_bytes()))
