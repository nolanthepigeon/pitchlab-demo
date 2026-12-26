"""V007 analysis gate, settled recommendations and match navigation."""
from pathlib import Path
import review_tabs

UI=Path(__file__).resolve().parent/'ui_src'
FILES=('app.faf3b29ef307.js','app.css')

def render(name,data):
    data=review_tabs.render(name,data)
    if name=='app.css':
        return data+b"""
.gate.research-gate .g-two{margin-top:12px}
.gate.research-gate .research-benefits{margin-top:4px;font-size:12px;line-height:1.8;overflow-wrap:anywhere}
.gate.research-gate .research-benefits b{color:#89c7ff}
#rep .wy-watch.strategy-history summary{font-size:16px;font-weight:700;line-height:1.6;padding-block:8px}
.strategy-result{border-top:1px solid #203241;padding:10px 4px;line-height:1.65}
#rep .strategy-result button{border:0;padding:2px 0;font-size:14px}
#rep .strategy-result span{display:block;margin:3px 0 0;font-size:14px}
"""
    if name!=FILES[0]:return data
    text=data.decode()
    def replace(old,new):
        nonlocal text
        if text.count(old)!=1:raise ValueError(old[:65])
        text=text.replace(old,new,1)
    start=text.index('let v=fo(t).available>0',text.index('function ka('))
    end=text.index('function $o(',start)
    replace(text[start:end], 'return researchGate(t,i,o.label+(r?" · "+r:"赛事研判"))}\n'+(UI/'research_gate.js').read_text())
    # The API only supplies a personal decision AFTER the day is opened.
    # Locked users can use the same real-sale gate from the priority tab.
    replace('s=Zo(t,t.dailyDecision,e),a=at(t,"canUseAutoRecommend",e),',
            'a=at(t,"canUseAutoRecommend",e),s=Zo(t,t.dailyDecision,e)||(!a&&xe(e).some(match=>bt(t,match))?{status:"available",headline:"当日赛事研判"}:null),')
    replace('e.innerHTML=hp(t)+bo(t)','e.innerHTML=hp(t)+strategyHistory(t)')
    # The individual match review remains independently available.
    a=text.index('function bo(t,e){')
    b=text.index('if(e)return`<div class="wy-watch">',a)
    c=text.index('function pp(t,e){',b)
    replace(text[a:c],'''function bo(t,e){
  if(!e||!xn(e)||(!Pt(t,e)&&!rt(e)))return "";
  const result=rt(e)?"已取消":Nt(e).ft.join("∶")+"　"+en(e);
  return `<div class="wy-watch"><strong>首次精选 · 北京时间</strong><button type="button" data-a="jumpMatch" data-m="${e.id}"><b>${m(e.matchDate.slice(5))}　${m(e.no)}　${m(I(e.home))} vs ${m(I(e.away))}　${m(result)}</b>${Cr(e)}</button></div>`;
}
'''+(UI/'strategy_history.js').read_text())
    return text.encode()

def adapt(name,text):
    if name!='local_ledger.py':return text
    settle='def settle_all(feed):\n    with local_accounts.connect(write=True) as db:\n        init(db)\n        now = now_ms()'
    assert text.count(settle)==1
    text=text.replace(settle,settle+'\n        import strategy_history\n        strategy_history.for_user(db, feed, None, now)')
    marker="        result['dailyDecision'] = None\n    return result"
    assert text.count(marker)==1
    return text.replace(marker,"""        result['dailyDecision'] = None
    import strategy_history
    result['strategyHistory'] = strategy_history.for_user(db, feed, result['dailyDecision'], now)
    return result""")
