"""V007 home revision, shared by the local and Cloudflare builds."""
FILES = ('index.html', 'style.css', 'app.faf3b29ef307.js')


def render(name, data):
    if name not in FILES:
        return data
    text = data.decode()
    def change(old, new):
        nonlocal text
        if text.count(old) != 1:
            raise ValueError(f'{name}: unexpected source for {old[:40]}')
        text = text.replace(old, new, 1)

    if name == 'index.html':
        start, end = text.index('<header>'), text.index('</header>')
        header = text[start:end]
        brand = '<b data-brand-name>稳茵量化风控沙盘</b><small data-brand-en>WENYIN QUANT</small>'
        assert header.count(brand) == 1
        change(header, header.replace(brand, '<b>稳茵</b>'))
        change('<a class="nav-act" href="#app">', '<a class="nav-act" href="#app" data-home-login>')
    elif name == 'style.css':
        change('.hero-sub{margin-top:16px;', '.hero-top h1 .mask+.mask{font-size:.68em}.hero-sub{margin-top:16px;')
        # A single line for the existing 22-character subtitle at mobile widths.
        change('.hero h1{font-size:clamp(28px,9vw,36px);line-height:1.22}',
               '.hero h1{font-size:clamp(28px,9vw,36px);line-height:1.22}'
               '.hero-top .hero-sub{font-size:min(1.25rem,calc((100vw - 64px)/22.5))}')
    else:
        title = '<span class="mask"><span>${a}</span></span>'
        change('<div class="hero-top"><h1>'+title+'</h1>',
               '<div class="hero-top"><h1>${a==="稳茵量化风控沙盘"?\'<span class="mask"><span>稳茵</span></span><span class="mask"><span>量化风控沙盘</span></span>\':`'+title+'`}</h1>')
        change('<a class="btn outline flip" href="#app">进入分析台</a>',
               '<a class="btn outline flip" href="#app" data-home-login>进入分析台</a>')
        # Only the five marked controls open the chosen form directly, including
        # when a session is already active. Leave the other #app routes alone.
        change('else if(t.target.closest("[data-home-reg]"))t.preventDefault(),me("#app","register");else if(t.target.closest("[data-home-login]"))t.preventDefault(),me("#app","login");',
               '''else if(t.target.closest("[data-home-reg],[data-home-login]")){
  const entry=t.target.closest("[data-home-reg],[data-home-login]"),mode=entry.hasAttribute("data-home-reg")?"register":"login";
  t.preventDefault();
  if(entry.closest("#site header, #home .hero")){We="#app";Qs("",!0,mode)}
  else me("#app",mode);
}''')
    return text.encode()
