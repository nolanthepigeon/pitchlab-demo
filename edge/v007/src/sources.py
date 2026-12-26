"""Public-domain European league schedules/results. Requires Python 3.9+ only.

fetch_history() returns a new list without writing it. Run this module to
refresh the local snapshot. No API key is needed for fixtures or results.
"""
import calendar
import concurrent.futures
import json
import os
import re
import statistics
import tempfile
import unicodedata
from datetime import datetime, timedelta, timezone
from pathlib import Path
from urllib.error import HTTPError
from urllib.parse import urlencode
from urllib.request import Request, urlopen
from zoneinfo import ZoneInfo, ZoneInfoNotFoundError

DATA = Path(__file__).resolve().parent / 'data' / 'history.json'
BASE = 'https://raw.githubusercontent.com/openfootball/football.json/master'
CN = timezone(timedelta(hours=8))
# Competition, stadium time zone, The Odds API sport code
LEAGUES = {
    'en': ('英超', 'Europe/London', 'soccer_epl'),
    'es': ('西甲', 'Europe/Madrid', 'soccer_spain_la_liga'),
    'it': ('意甲', 'Europe/Rome', 'soccer_italy_serie_a'),
    'de': ('德甲', 'Europe/Berlin', 'soccer_germany_bundesliga'),
    'fr': ('法甲', 'Europe/Paris', 'soccer_france_ligue_one'),
}
# Stable names across seasons. Strings after "|" are aliases for lookup only.
_NAMES = """伯恩茅斯|AFC Bournemouth|Bournemouth
阿森纳|Arsenal FC
阿斯顿维拉|Aston Villa FC
布伦特福德|Brentford FC
布莱顿|Brighton & Hove Albion FC|Brighton and Hove Albion|Brighton
伯恩利|Burnley FC
切尔西|Chelsea FC
考文垂|Coventry City FC|Coventry
水晶宫|Crystal Palace FC
埃弗顿|Everton FC
富勒姆|Fulham FC
赫尔城|Hull City AFC
伊普斯维奇|Ipswich Town FC|Ipswich
利兹联|Leeds United FC|Leeds
莱斯特城|Leicester City FC|Leicester
利物浦|Liverpool FC
曼城|Manchester City FC|Man City
曼联|Manchester United FC|Man United|Man Utd
纽卡斯尔联|Newcastle United FC|Newcastle
诺丁汉森林|Nottingham Forest FC|Nott'm Forest
南安普顿|Southampton FC
桑德兰|Sunderland AFC
热刺|Tottenham Hotspur FC|Tottenham
西汉姆联|West Ham United FC|West Ham
狼队|Wolverhampton Wanderers FC|Wolves|Wolverhampton
海登海姆|1. FC Heidenheim 1846|Heidenheim|1. FC Heidenheim
科隆|1. FC Köln|Koln|FC Koln
柏林联合|1. FC Union Berlin|Union Berlin
美因茨|1. FSV Mainz 05|Mainz|Mainz 05
勒沃库森|Bayer 04 Leverkusen|Bayer Leverkusen|Leverkusen
多特蒙德|Borussia Dortmund|Dortmund
门兴格拉德巴赫|Borussia Mönchengladbach|Borussia Monchengladbach|Borussia M'gladbach
法兰克福|Eintracht Frankfurt|Frankfurt
奥格斯堡|FC Augsburg|Augsburg
拜仁慕尼黑|FC Bayern München|Bayern Munich|Bayern Munchen
沙尔克04|FC Schalke 04|Schalke 04
圣保利|FC St. Pauli 1910|St. Pauli|FC St. Pauli
汉堡|Hamburger SV|Hamburg
荷尔斯泰因基尔|Holstein Kiel
莱比锡|RB Leipzig|Leipzig
弗赖堡|SC Freiburg|Freiburg
帕德博恩|SC Paderborn 07|Paderborn
埃尔沃斯堡|SV 07 Elversberg|Elversberg|SV Elversberg
云达不来梅|SV Werder Bremen|Werder Bremen
霍芬海姆|TSG 1899 Hoffenheim|Hoffenheim|TSG Hoffenheim
斯图加特|VfB Stuttgart|Stuttgart
波鸿|VfL Bochum 1848|Bochum|VfL Bochum
沃尔夫斯堡|VfL Wolfsburg|Wolfsburg
毕尔巴鄂竞技|Athletic Club|Athletic Bilbao|Athletic Club Bilbao
奥萨苏纳|CA Osasuna|Osasuna
莱加内斯|CD Leganés|Leganes
马德里竞技|Club Atlético de Madrid|Atletico Madrid|Atletico de Madrid
阿拉维斯|Deportivo Alavés|Alaves
埃尔切|Elche CF
巴塞罗那|FC Barcelona|Barcelona
赫塔费|Getafe CF
赫罗纳|Girona FC
莱万特|Levante UD|Levante
马拉加|Málaga CF
塞尔塔|RC Celta de Vigo|Celta Vigo|Celta de Vigo
拉科鲁尼亚|RC Deportivo La Coruña|Deportivo La Coruna
西班牙人|RCD Espanyol de Barcelona|Espanyol|RCD Espanyol
马略卡|RCD Mallorca|Mallorca
巴列卡诺|Rayo Vallecano de Madrid|Rayo Vallecano
皇家贝蒂斯|Real Betis Balompié|Real Betis
皇家马德里|Real Madrid CF
皇家奥维耶多|Real Oviedo
桑坦德竞技|Real Racing Club de Santander|Racing Santander
皇家社会|Real Sociedad de Fútbol|Real Sociedad
巴拉多利德|Real Valladolid CF|Valladolid
塞维利亚|Sevilla FC
拉斯帕尔马斯|UD Las Palmas|Las Palmas
瓦伦西亚|Valencia CF
比利亚雷亚尔|Villarreal CF
AC米兰|AC Milan|Milan
蒙扎|AC Monza|Monza
比萨|AC Pisa 1909|Pisa
佛罗伦萨|ACF Fiorentina|Fiorentina
罗马|AS Roma|Roma
亚特兰大|Atalanta BC|Atalanta
博洛尼亚|Bologna FC 1909|Bologna
卡利亚里|Cagliari Calcio|Cagliari
科莫|Como 1907|Como
恩波利|Empoli FC
国际米兰|FC Internazionale Milano|Inter Milan|Inter|Internazionale
弗罗西诺内|Frosinone Calcio|Frosinone
热那亚|Genoa CFC|Genoa
维罗纳|Hellas Verona FC|Verona
尤文图斯|Juventus FC
帕尔马|Parma Calcio 1913|Parma
拉齐奥|SS Lazio|Lazio
那不勒斯|SSC Napoli|Napoli
都灵|Torino FC
克雷莫内塞|US Cremonese|Cremonese
莱切|US Lecce|Lecce
萨索洛|US Sassuolo Calcio|Sassuolo
乌迪内斯|Udinese Calcio|Udinese
威尼斯|Venezia FC
欧塞尔|AJ Auxerre|Auxerre
摩纳哥|AS Monaco FC|Monaco
圣埃蒂安|AS Saint-Étienne|Saint Etienne
昂热|Angers SCO|Angers
特鲁瓦|ES Troyes AC|Troyes
洛里昂|FC Lorient|Lorient
梅斯|FC Metz|Metz
南特|FC Nantes|Nantes
勒阿弗尔|Le Havre AC|Le Havre
勒芒|Le Mans FC
里尔|Lille OSC|Lille
蒙彼利埃|Montpellier HSC|Montpellier
尼斯|OGC Nice|Nice
里昂|Olympique Lyonnais|Lyon
马赛|Olympique de Marseille|Marseille
巴黎FC|Paris FC
巴黎圣日耳曼|Paris Saint-Germain FC|PSG
斯特拉斯堡|RC Strasbourg Alsace|Strasbourg
朗斯|Racing Club de Lens|RC Lens|Lens
布雷斯特|Stade Brestois 29|Brest
雷恩|Stade Rennais FC 1901|Rennes|Stade Rennais
兰斯|Stade de Reims|Reims
图卢兹|Toulouse FC"""


def _key(name):
    s = unicodedata.normalize('NFKD', name).encode('ascii', 'ignore').decode().lower()
    return re.sub('[^a-z0-9]', '', re.sub(r'\s+(fc|afc|cf)$', '', s))


NAMES = {}
for _entry in _NAMES.splitlines():
    _cn, *_aliases = _entry.split('|')
    for _name in _aliases:
        NAMES[_key(_name)] = _cn


def _read(url, headers=None):
    req = Request(url, headers={'User-Agent': 'WenyinLocal/1.0', 'Accept': 'application/json', **(headers or {})})
    with urlopen(req, timeout=14) as r:
        raw = r.read(5_000_001)
    if len(raw) > 5_000_000:
        raise ValueError('数据源响应过大，未导入')
    return json.loads(raw)


def _kickoff(code, date, time):
    dt = datetime.fromisoformat(date)
    if not time:
        return dt.date().isoformat(), ''
    dt = datetime.fromisoformat(date + 'T' + time)
    try:
        tz = ZoneInfo(LEAGUES[code][1])
    except ZoneInfoNotFoundError:
        # Europe since 1996. Football matches here take place after the
        # Sunday clock change. Support Windows hosts with no IANA database.
        def last_sunday(month):
            d = datetime(dt.year, month, calendar.monthrange(dt.year, month)[1])
            return d - timedelta(days=(d.weekday() + 1) % 7)
        dst = last_sunday(3) <= dt < last_sunday(10)
        tz = timezone(timedelta(hours=int(code != 'en') + int(dst)))
    result = dt.replace(tzinfo=tz).astimezone(CN)
    return result.strftime('%Y-%m-%d'), result.strftime('%H:%M')


def _pair(value):
    if isinstance(value, list) and len(value) == 2 and all(type(i) is int and 0 <= i < 100 for i in value):
        return tuple(value)
    return None, None


def parse_season(payload, code, year, now=None):
    """Normalize OpenFootball's old list score and current ft/ht object."""
    now = now or datetime.now(CN)
    rows = []
    for m in payload['matches']:
        if m.get('status') in ('canceled', 'cancelled', 'postponed', 'abandoned', 'awarded'):
            continue
        score = m.get('score') or {}
        hg, ag = _pair(score.get('ft') if isinstance(score, dict) else score)
        hhg, hag = _pair(score.get('ht') if isinstance(score, dict) else None)
        date, time = _kickoff(code, m['date'], m.get('time'))
        if hg is None and (date < now.date().isoformat() or
                           (date == now.date().isoformat() and time and time <= now.strftime('%H:%M'))):
            # Past games with no reported score are neither results nor future fixtures.
            continue
        names = [str(m[k]).strip() for k in ('team1', 'team2')]
        home, away = [NAMES.get(_key(name), name) for name in names]
        if not home or not away or home == away:
            raise ValueError('球队名称异常')
        rows.append(dict(
            id=f'of-{code}-{year}-{_key(names[0])}-{_key(names[1])}',
            date=date, time=time, league=LEAGUES[code][0], home=home, away=away,
            hg=hg, ag=ag, hhg=hhg, hag=hag, odds=None, source='OpenFootball',
            season=year, round=m.get('round', '').replace('Matchday ', ''),
        ))
    if len({row['id'] for row in rows}) != len(rows):
        raise ValueError(f'{year} {code} 赛程重复')
    return rows


def _download(task):
    code, year = task
    path = f'{year}-{(year + 1) % 100:02d}/{code}.1.json'
    payload = _read(f'{BASE}/{path}')
    if not isinstance(payload.get('matches'), list) or not payload['matches']:
        raise ValueError(f'{year} {code} 暂无赛程')
    return parse_season(payload, code, year, datetime(1990, 1, 1, tzinfo=CN))


def _ordered(rows):
    return sorted(rows, key=lambda m: (m['date'], m['time'] or '99:99', m['id']))


def read_local():
    return json.loads(DATA.read_text(encoding='utf-8')) if DATA.exists() else []


def save_history(rows):
    """Replace the snapshot only after the complete file has been written."""
    if not rows:
        raise ValueError('无可用比赛，保留原数据')
    DATA.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.NamedTemporaryFile(dir=DATA.parent, mode='w', encoding='utf-8', delete=False) as f:
        tmp = Path(f.name)
        json.dump(rows, f, ensure_ascii=False, separators=(',', ':'), allow_nan=False)
    try:
        os.replace(tmp, DATA)
    finally:
        tmp.unlink(missing_ok=True)


_FD_CODES = {'en': 'PL', 'de': 'BL1', 'fr': 'FL1', 'es': 'PD', 'it': 'SA'}


def _optional(provider, url, headers=None):
    """Do not put URLs containing a user's key in the error messages."""
    try:
        return _read(url, headers)
    except HTTPError as error:
        message = f'{provider} 返回 HTTP {error.code}，请检查密钥、套餐及用量'
    except Exception:
        message = f'{provider} 请求失败，请检查网络连接或取消对应环境变量'
    raise RuntimeError(message) from None


def _lookup(rows, code, year):
    return {(m['home'], m['away']): m for m in rows
            if m['league'] == LEAGUES[code][0] and m['season'] == year}


def _team(team):
    for key in ('name', 'shortName'):
        name = NAMES.get(_key(team.get(key) or ''))
        if name:
            return name
    return None


def _fd_enrich(lookup, matches, year):
    """Match only the same season and an exact, ordered, canonical team pair."""
    for item in matches:
        if item.get('season', {}).get('startDate', '')[:4] != str(year):
            continue
        match = lookup.get((_team(item['homeTeam']), _team(item['awayTeam'])))
        if not match:
            continue
        state = item.get('status')
        if state in ('CANCELLED', 'POSTPONED', 'SUSPENDED', 'AWARDED'):
            match['_skip'] = True
            continue
        when = datetime.fromisoformat(item['utcDate'].replace('Z', '+00:00')).astimezone(CN)
        if state == 'FINISHED':
            score = item['score']
            ft, ht = score.get('fullTime') or {}, score.get('halfTime') or {}
            hg, ag = _pair([ft.get('home'), ft.get('away')])
            if hg is None:
                continue
            hhg, hag = _pair([ht.get('home'), ht.get('away')])
            if hhg is not None or (match['hg'], match['ag']) != (hg, ag):
                match.update(hhg=hhg, hag=hag)
            match.update(hg=hg, ag=ag)
        elif state != 'TIMED' or match['hg'] is not None:
            continue
        match.update(source='Football-Data.org', date=when.date().isoformat(), time=when.strftime('%H:%M'))


def _with_odds(lookup, events, now):
    for event in events:
        home, away = event['home_team'], event['away_team']
        m = lookup.get((NAMES.get(_key(home)), NAMES.get(_key(away))))
        if m is None or m['hg'] is not None:
            continue
        kickoff = datetime.fromisoformat(event['commence_time'].replace('Z', '+00:00')).astimezone(CN)
        if kickoff <= now or abs((datetime.fromisoformat(m['date']).date() - kickoff.date()).days) > 4:
            continue
        samples = []
        for bookmaker in event.get('bookmakers', []):
            for market in bookmaker.get('markets', []):
                if market.get('key') != 'h2h':
                    continue
                prices = {o['name']: o.get('price') for o in market.get('outcomes', [])}
                triple = [prices.get(n) for n in (home, 'Draw', away)]
                if all(type(v) in (int, float) and 1 < v < 10000 for v in triple):
                    samples.append(triple)
                    break
        if samples:
            m.update(odds=[round(statistics.median(values), 2) for values in zip(*samples)],
                     oddsSource='The Odds API', oddsAt=now.isoformat(timespec='seconds'),
                     oddsBooks=len(samples), date=kickoff.date().isoformat(), time=kickoff.strftime('%H:%M'))


def fetch_history(*, include_optional=True):
    """Return a refreshed list or raise without changing the previous snapshot.

    Completed seasons are kept on disk. Refresh all five leagues in the current
    European season, then optionally supplement exact matches with keyed APIs.
    """
    now = datetime.now(CN)
    year = now.year if now.month >= 7 else now.year - 1
    cached = read_local()
    rows, todo = [], []
    for y in range(year - 2, year + 1):
        for code, (league, _, _) in LEAGUES.items():
            previous = [m for m in cached if m.get('season') == y and m['league'] == league
                        and m['hg'] is not None]
            # Use previous seasons offline unless an archive is incomplete.
            if y < year and len(previous) >= (290 if code in ('de', 'fr') else 365):
                rows.extend(previous)
            else:
                todo.append((code, y))
    with concurrent.futures.ThreadPoolExecutor(max_workers=3) as pool:
        for result in pool.map(_download, todo):
            rows.extend(result)
    token = include_optional and os.environ.get('FOOTBALL_DATA_TOKEN', '').strip()
    odds_key = include_optional and os.environ.get('THE_ODDS_API_KEY', '').strip()
    for code, (_, _, sport) in LEAGUES.items():
        index = _lookup(rows, code, year)
        if token:
            url = 'https://api.football-data.org/v4/competitions/' + _FD_CODES[code] + '/matches'
            data = _optional('Football-Data.org', url, {'X-Auth-Token': token})
            _fd_enrich(index, data['matches'], year)
        if odds_key:
            params = urlencode(dict(apiKey=odds_key, regions='eu', markets='h2h', oddsFormat='decimal'))
            url = f'https://api.the-odds-api.com/v4/sports/{sport}/odds/?{params}'
            payload = _optional('The Odds API', url)
            _with_odds(index, payload, datetime.now(CN))
    by_id = {r['id']: r for r in rows if not r.get('_skip')}
    live_ids = set(by_id)
    for m in cached:
        if m.get('source') not in ('OpenFootball', 'Football-Data.org'):
            continue
        # Preserve previously observed results and pre-match quotes, even if
        # an upstream dataset temporarily loses them or the network key is off.
        current = by_id.get(m['id'])
        if m['hg'] is not None and (not current or current['hg'] is None):
            by_id[m['id']] = m
        elif current and m.get('odds') and not current.get('odds') and m.get('oddsAt'):
            # No automatic request to metered feeds. Keep a dated quote only for the identical fixture.
            if not m.get('time') or any(m.get(k)!=current.get(k) for k in ('home','away','league','date','time')):
                continue
            try:
                observed = datetime.fromisoformat(m['oddsAt'])
                kickoff = datetime.fromisoformat(m['date']+'T'+m['time']).replace(tzinfo=CN)
                if observed <= datetime.now(CN) and observed < kickoff:
                    current.update({key: m[key] for key in ('odds', 'oddsSource', 'oddsAt', 'oddsBooks') if key in m})
            except (TypeError, ValueError):
                continue
    when = now.strftime('%Y-%m-%d %H:%M')
    return _ordered([m for m in by_id.values() if m['hg'] is not None or
                     (m['id'] in live_ids and m['date'] + ' ' + (m['time'] or '23:59') > when)])


if __name__ == '__main__':
    try:
        updated = fetch_history()
        save_history(updated)
        print('已保存', len(updated), '场，其中完场', sum(m['hg'] is not None for m in updated),
              '场，含市场赔率', sum(bool(m['odds']) for m in updated), '场。')
    except Exception as exc:
        raise SystemExit('未完成同步，已保留原数据。' + str(exc))
