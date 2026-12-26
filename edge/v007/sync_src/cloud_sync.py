"""V007 public feeds for a Python Durable Object.

Only the supplied fetch_bytes adapter performs network I/O. The caller loads
and commits the three JSON values, including the quote locks in raw. All
observations are from the V007 sources; synthetic fixtures are added separately.
"""
import asyncio
import hashlib
import json
import re
import time
from copy import deepcopy
from datetime import date, datetime, timezone, timedelta
from urllib.parse import urlencode

import causal
import cn_scores
import database
import feed_state
import fixture_ranks
import forecast
import lineups
import live_scores as live
import m0
import markets
import official_football as official
import offer_router
import pending_schedule
import match_context
import public_matches
import recent
import sources
import strategy_service

BJ = markets.BJ
JSON = {'User-Agent': 'WenyinLocal/1.0', 'Accept': 'application/json'}
HTML = {'User-Agent': 'WenyinLocal/1.0', 'Accept': 'text/html'}
DAY = 86_400_000


def _stamp():
    return int(time.time() * 1000)


def _html(data):
    # CPython and Pyodide both accept bytes. Some Pyodide installations do
    # not bundle the CJK codecs, so use the runtime decoder when necessary.
    if re.search(br'charset=["\']?utf-8', data[:1024], re.I):
        return b'<!--charset="utf-8"-->' + data
    try:
        import codecs
        codecs.lookup('gb18030')
    except LookupError:
        import js
        from pyodide.ffi import to_js
        text = js.TextDecoder.new('gb18030').decode(to_js(data))
        return b'<!--charset="utf-8"-->' + str(text).encode('utf8')
    return data


class _Refresh:
    def __init__(self, raw, fetch_bytes):
        self.fetch_bytes = fetch_bytes
        # Cold starts must not reset backfill or standings retry timers.
        self.state = raw.setdefault('_sync', {})
        self.cn_retries = self.state.setdefault('cn', {})
        self.lineup_retries = self.state.setdefault('xi', {})
        self.ranks = self.state.setdefault('ranks', {})
        self.official_retries = self.state.setdefault('official', {})
        self.incomplete = False
        now = time.time()
        for key in list(self.ranks):
            if self.ranks[key][0] <= now:
                del self.ranks[key]
        for key in list(self.official_retries):
            if self.official_retries[key] <= now:
                del self.official_retries[key]

    async def _get(self, url, headers=JSON, timeout=5, limit=3_000_000):
        if not url.startswith('https://'):
            raise ValueError('只允许 HTTPS 赛事来源')
        try:
            data = await self.fetch_bytes(url, headers=dict(headers), timeout=timeout)
        except Exception as exc:
            raise OSError('数据源请求未完成') from exc
        if not data or len(data) > limit:
            raise ValueError('数据源响应为空或超过上限')
        return data

    async def _official_query(self, key):
        if key == 'offers':
            method = official.CALCULATOR
            params = dict(channel='c')
        else:
            method = official.RESULT
            params = dict(matchBeginDate=key, matchEndDate=key, leagueId='', pageSize=50,
                          pageNo=1, isFix=0, matchPage=1, pcOrWap=1)
        url = official.ROOT + method + '?' + urlencode(params)
        body = json.loads(await self._get(url, dict(JSON, Referer='https://www.sporttery.cn/')))
        value = body.get('value')
        if body.get('success') is False or not isinstance(value, dict):
            raise ValueError('中国竞彩网响应异常')
        if key == 'offers':
            groups = value.get('matchInfoList')
            if not isinstance(groups, list):
                raise ValueError('中国竞彩网赛程格式变化')
            items = []
            for group in groups:
                for item in group['subMatchList']:
                    if isinstance(item, dict):
                        items.append(dict(item, businessDate=item.get('businessDate') or group.get('businessDate')))
            if groups and not items and any(group['subMatchList'] for group in groups):
                raise ValueError('中国竞彩网未返回有效场次')
            return items
        records = value.get('matchResult')
        if not isinstance(records, list) or any(not isinstance(r, dict) for r in records):
            raise ValueError('中国竞彩网赛果格式变化')
        return records

    async def _primary(self, rows):
        """Query current markets and results independently on each cloud cycle."""
        now = datetime.now(BJ)
        today = now.date().isoformat()
        clock = time.time()
        pending = {row['date'] for row in rows if isinstance(row.get('date'), str)
                   and row['date'] < today and row.get('liveStatus') != 'cancelled' and
                   (row.get('hg') is None or row.get('scoreSource') != fixture_ranks.OFFICIAL)}
        prior = sorted(d for d in pending if clock >= self.official_retries.get(d, 0))
        jobs = ['offers', today] + prior[-1:]
        replies = await asyncio.gather(*(self._official_query(k) for k in jobs), return_exceptions=True)
        results = []
        offers = {}
        stats = dict(attempted=len(jobs), succeeded=0, matched=0)
        for key, records in zip(jobs, replies):
            if key not in ('offers', today):
                self.official_retries[key] = clock + official.RETRY
            if isinstance(records, BaseException):
                continue
            if key == 'offers':
                offers = offer_router.primary(records, now)
                self.incomplete = len(offers) != len(records)
                if records and not offers:
                    continue
            else:
                results.append(records)
            stats['succeeded'] += 1
        return offers, results, stats

    async def _offers(self, rows, providers, offers):
        backup = None
        requested = self.incomplete or offer_router.needs_backup(offers, rows, datetime.now(BJ))
        if requested:
            try:
                data = await self._get(markets.URL, HTML, timeout=9)
                backup = markets.parse(_html(data), datetime.now(BJ))
            except Exception as exc:
                print('500.com', type(exc).__name__)
        providers['backup_offers'] = feed_state.observation(
            providers.get('backup_offers'), attempted=int(requested),
            succeeded=int(backup is not None), matched=len(backup or []))
        if not offers and backup is None:
            raise ValueError('赛程来源均无有效数据')
        now = datetime.now(BJ)
        fresh = offer_router.combined(offers, backup or [], rows, now)
        if not fresh and (offers or backup):
            raise ValueError('赛程编号冲突')
        return markets.merge(deepcopy(rows), fresh, now), len(fresh), int(now.timestamp()*1000)

    async def _page(self, day=None):
        if day is None and hasattr(self,'current_page'):
            if self.current_page is None:
                raise OSError('当前比分页不可用')
            return self.current_page
        url = cn_scores.URL if day is None else cn_scores.URL + '?e=' + day
        if day is None:
            self.current_page = None
        raw = _html(await self._get(url, HTML, timeout=6, limit=cn_scores.LIMIT))
        if day is None:
            self.current_page = raw
        return raw

    async def _scoreboard(self, slug, day):
        events = json.loads(await self._get(f'{live.ROOT}/{slug}/scoreboard?dates={day}'))['events']
        if not isinstance(events, list):
            raise ValueError('ESPN 赛况格式变化')
        return events

    async def _summary(self, slug, event_id):
        return json.loads(await self._get(f'{live.ROOT}/{slug}/summary?event={event_id}'))

    async def fetch_scores(self, games, *, stats=None):
        """当前比赛日加至多一个未完成的旧比赛日。旧日按半小时重试。"""
        if stats is None:
            stats = {}
        stats.update(attempted=0, succeeded=0, matched=0, skipped=0)
        if not any(g.get('liveStatus') != 'cancelled' and
                   (g.get('hg') is None or g.get('ht') is None or len(g.get('teamRanks') or {}) < 2)
                   for g in games):
            return games
        matched = set()
        stats['attempted'] += 1
        stamp = int(time.time() * 1000)
        current_error = None
        try:
            rows = cn_scores.parse_scores(await self._page(), games, stamp, matched=matched)
            stats.update(succeeded=1, matched=len(matched))
        except (OSError, ValueError) as exc:
            # An empty or unreachable current page does not prevent a dated
            # archive from supplying results for a previous lottery day.
            current_error = exc
            rows = [dict(game) for game in games]
        now = datetime.now(BJ)
        days, rank_days = set(), set()
        for index, row in enumerate(rows):
            if index in matched:
                continue
            need_score = row.get('hg') is None and row.get('ag') is None and row.get('liveStatus') != 'cancelled'
            need_rank = any(not (row.get('teamRanks', {}).get(side) or {}).get('label')
                            and not (row.get('sports', {}).get(side+'Standing') or {}).get('rank')
                            for side in ('home','away'))
            if not need_score and not need_rank:
                continue
            try:
                day = date.fromisoformat(row['day'])
                ko = datetime.strptime(row['date'] + ' ' + row['time'], '%Y-%m-%d %H:%M').replace(tzinfo=BJ)
            except (KeyError, TypeError, ValueError):
                continue
            if day < now.date() and ko < now - timedelta(hours=3):
                (days if need_score else rank_days).add(day.isoformat())
        for d in list(self.cn_retries):
            if stamp - self.cn_retries[d] >= 30 * 60_000:
                del self.cn_retries[d]
        pending = days.difference(self.cn_retries) or rank_days.difference(self.cn_retries)
        if pending:
            day = max(pending)
            self.cn_retries[day] = stamp
            stats['attempted'] += 1
            try:
                rows = cn_scores.parse_scores(await self._page(day), rows, int(time.time() * 1000), expected_day=day, matched=matched)
                stats['succeeded'] += 1
                stats['matched'] = len(matched)
            except (OSError, ValueError):
                # A missing archive should not discard current-day results.
                pass
        if current_error is not None and not stats['succeeded']:
            raise current_error
        return rows

    async def fetch_live(self, games, *, stats=None):
        """Return every game, preserving order and IDs. No requests for inactive days.

        At most six requests, one per league/date, with five-second socket timeouts.
        A failed feed never erases a local result. If all requests fail, signal the
        failure to the caller so that the UI can keep its previous update time.
        """
        # Each request covers a league/date, and can match several fixtures.
        if stats is None:
            stats = {}
        stats.update(attempted=0, succeeded=0, matched=0, skipped=0)
        rows = [dict(g) for g in games]
        now = datetime.now(BJ)
        groups = {}
        for game in rows:
            if game.get('hg') is not None or game.get('ag') is not None or game.get('liveStatus') == 'cancelled':
                continue
            try:
                kickoff = datetime.strptime(game['date'] + ' ' + game['time'], '%Y-%m-%d %H:%M').replace(tzinfo=BJ)
            except (KeyError, TypeError, ValueError):
                continue
            if not -3600 <= (now - kickoff).total_seconds() <= 36 * 3600:
                continue
            slug = live.SLUG.get(game.get('league'))
            ids = [live._team_id(game, side) for side in ('home', 'away')]
            if not slug or any(not ids[i] and not live._known(game, side)
                               for i, side in enumerate(('home', 'away'))):
                stats['skipped'] += 1
                continue
            key = (slug, kickoff.astimezone(timezone.utc).strftime('%Y%m%d'))
            groups.setdefault(key, []).append((game, kickoff, ids))
        if not groups:
            return rows
        priority = sorted(groups, key=lambda key: min(abs((now - ko).total_seconds())
                                                      for _, ko, _ in groups[key]))[:live.MAX_REQUESTS]
        stats['attempted'] = len(priority)
        # Keep at most two full decoded scoreboard responses in memory.
        for offset in range(0, len(priority), 2):
            batch = priority[offset:offset + 2]
            results = await asyncio.gather(*(self._scoreboard(*g) for g in batch), return_exceptions=True)
            for group, events in zip(batch, results):
                if isinstance(events, Exception):
                    continue
                stats['succeeded'] += 1
                stamp = int(time.time() * 1000)
                for game, kickoff, ids in groups[group]:
                    for event in events:
                        try:
                            if live._update(game, event, kickoff, ids, stamp):
                                stats['matched'] += 1
                                break
                        except (ValueError, TypeError, AttributeError, KeyError, IndexError):
                            continue
        if not stats['succeeded']:
            raise RuntimeError('ESPN 暂时无法访问，保留上次赛况')
        return rows

    async def _event(self, game, slug, kickoff):
        event_id = str(game.get('espnEventId') or '')
        if re.fullmatch(r'\d{1,14}', event_id):
            return event_id
        date = kickoff.astimezone(timezone.utc).strftime('%Y%m%d')
        for event in await self._scoreboard(slug, date):
            if not lineups._valid_time(event['date'], kickoff):
                continue
            teams = {c['homeAway']: c['team'] for c in event['competitions'][0]['competitors']}
            if lineups._matched(game, teams) and re.fullmatch(r'\d{1,14}', str(event['id'])):
                return str(event['id'])
        return None

    async def _enrich(self, task):
        """One task per fixture. Distinguish a valid lookup from a roster change."""
        game, slug, kickoff = task
        try:
            event_id = await self._event(game, slug, kickoff)
            if not event_id:
                return game, True, False
            summary = await self._summary(slug, event_id)
            header = summary['header']
            comp = header['competitions'][0]
            if (str(header['id']) != event_id or header['league']['slug'] != slug
                    or not lineups._valid_time(comp['date'], kickoff)):
                return game, True, False
            teams = {c['homeAway']: c['team'] for c in comp['competitors']}
            if not lineups._matched(game, teams):
                return game, True, False
            sports = dict(game.get('sports') or {})
            stamp = int(time.time() * 1000)
            changed = False
            for roster in summary.get('rosters') or []:
                side = roster.get('homeAway')
                if side not in teams or str(roster['team']['id']) != str(teams[side]['id']):
                    continue
                key = side + 'Lineup'
                prev = sports.get(key) or {}
                if prev.get('confirmed') and prev.get('eventId') == event_id and len(prev.get('xi', [])) == 11:
                    continue
                lineup = lineups._lineup(roster, event_id, stamp)
                if lineup:
                    sports[key] = lineup
                    changed = True
            if changed:
                sports['lineupUpdatedAt'] = stamp
                game['sports'] = sports
            game['espnEventId'] = event_id
            return game, True, changed
        except (OSError, KeyError, IndexError, ValueError, TypeError, AttributeError):
            return game, False, False

    async def fetch_lineups(self, games, *, stats=None):
        """Copy all rows, then update up to two due, unconfirmed fixtures.

        Called after fetch_live. When the event ID is available there is no
        separate scoreboard request. A failure on one fixture leaves others usable.
        """
        if stats is None:
            stats = {}
        stats.update(attempted=0, succeeded=0, matched=0, skipped=0)
        rows = [dict(m) for m in games]
        now = datetime.now(live.BJ)
        clock = time.time()
        for k in list(self.lineup_retries):
            if clock - self.lineup_retries[k] >= lineups.RETRY_SECONDS:
                self.lineup_retries.pop(k, None)
        requests = []
        for i, game in enumerate(rows):
            if game.get('hg') is not None or game.get('ag') is not None or game.get('liveStatus') == 'paused':
                continue
            info = game.get('sports') or {}
            if all((info.get(k) or {}).get('confirmed') and len(info[k].get('xi') or []) == 11
                   for k in ('homeLineup', 'awayLineup')):
                continue
            try:
                ko = datetime.strptime(game['date'] + ' ' + game['time'], '%Y-%m-%d %H:%M').replace(tzinfo=live.BJ)
            except (KeyError, TypeError, ValueError):
                continue
            delta = (ko - now).total_seconds()
            if not -3 * 3600 <= delta <= 90 * 60:
                continue
            slug = live.SLUG.get(game.get('league'))
            if not slug or not all(live._team_id(game, k) or live._known(game, k) for k in ('home', 'away')):
                stats['skipped'] += 1
                continue
            marker = '|'.join((slug, str(game.get('id')), ko.isoformat()))
            if marker not in self.lineup_retries:
                requests.append((abs(delta), i, marker, (game, slug, ko)))
        due = sorted(requests)[:lineups.MAX_GAMES]
        if not due:
            return rows
        for _, _, marker, _ in due:
            self.lineup_retries[marker] = clock
        stats['attempted'] = len(due)
        results = await asyncio.gather(*(self._enrich(r[-1]) for r in due))
        for item, (fresh, success, changed) in zip(due, results):
            rows[item[1]] = fresh
            stats['succeeded'] += int(success)
            stats['matched'] += int(changed)
        return rows

    async def _table(self, slug, season):
        url = f'https://site.api.espn.com/apis/v2/sports/soccer/{slug}/standings?season={season}'
        raw = await self._get(url, limit=2_000_000)
        body = json.loads(raw)
        if (body.get('season') or {}).get('year') != season:
            raise ValueError('ESPN 积分榜赛季不一致')
        out = []
        def collect(group):
            for row in group.get('standings', {}).get('entries', []):
                team = row.get('team') or {}
                rank = next((v['value'] for v in row['stats'] if v.get('name') == 'rank'),None)
                if str(team.get('id','')).isdigit() and type(rank) in (int,float) and rank == int(rank) and 0 < rank < 200:
                    out.append(({k: team.get(k) for k in ('id', 'displayName', 'name', 'shortDisplayName')}, int(rank)))
            for child in group.get('children',[]):
                collect(child)
        collect(body)
        if not out:
            raise ValueError('ESPN 积分榜为空')
        return out

    async def fetch_missing(self, rows, *, stats=None):
        """Acquire only actual missing pre-match ranks, never use today's standings
        for an already finished historical fixture."""
        if stats is None:
            stats = {}
        stats.update(attempted=0,succeeded=0,matched=0,skipped=0)
        now = datetime.now(live.BJ)
        stamp = int(now.timestamp()*1000)
        clock = time.time()
        found = set()
        for pos,row in enumerate(rows):
            if not row.get('mid') and not row.get('sportteryId'):
                continue
            if row.get('hg') is not None or row.get('liveStatus') in ('cancelled','paused','live','finished'):
                continue
            try:
                kickoff = datetime.fromisoformat(row['date']+'T'+row['time']).replace(tzinfo=live.BJ)
            except (ValueError,TypeError,KeyError):
                continue
            if kickoff <= now:
                continue
            known = row.get('teamRanks') or {}
            sports = row.get('sports') or {}
            for side in ('home','away'):
                if (known.get(side) or {}).get('label') or (sports.get(side+'Standing') or {}).get('rank'):
                    continue
                id_ = live._team_id(row,side)
                name = live._known(row,side)
                if not (id_ or name):
                    continue
                league = row.get('league')
                candidates = fixture_ranks.CUP_LEAGUES.get(league,[(live.SLUG.get(league),league)])
                for slug,league_name in candidates:
                    if not slug:
                        continue
                    season = kickoff.year if kickoff.month >= 7 or slug in ('jpn.1','usa.1','bra.1','arg.1') else kickoff.year-1
                    cache_key = f'{slug}|{season}'
                    cached = self.ranks.get(cache_key)
                    if not cached or clock>=cached[0]:
                        if stats['attempted']>=4:
                            continue
                        stats['attempted']+=1
                        try:
                            entries = await self._table(slug,season)
                        except (OSError,ValueError,TypeError,KeyError,AttributeError):
                            entries = []
                        else:
                            stats['succeeded']+=1
                        cached = self.ranks[cache_key] = (clock+(1800 if entries else 600),entries)
                    hits = {rank for team,rank in cached[1] if
                            (str(team['id'])==id_ if id_ else
                             any(live.NAMES.get(live._key(team[k])) == name for k in ('displayName','name','shortDisplayName') if team.get(k)))}
                    if len(hits)!=1:
                        continue
                    rank = str(hits.pop())
                    if league!=league_name:
                        rank = league_name+rank
                    fixture_ranks.merge(row,{side:rank},'ESPN 联赛积分榜',stamp)
                    found.add(pos)
                    break
        stats['matched']=len(found)
        return rows

    async def update(self, doc):
        now=datetime.now(BJ)
        stamp=int(now.timestamp()*1000)
        rows=deepcopy(doc['matches'])
        warnings=[]
        verified=False
        providers=doc.setdefault('providers',{})
        offers, results, official_stats = await self._primary(rows)
        try:
            rows, count, stamp = await self._offers(rows, providers, offers)
            providers['offers']=feed_state.observation(providers.get('offers'),attempted=1,succeeded=1,
                                                       matched=count,stamp=stamp)
            doc['captured']=stamp
            verified=True
        except Exception as exc:
            providers['offers']=feed_state.observation(providers.get('offers') or {'lastSuccess':doc.get('captured')},attempted=1)
            warnings.append('赛程更新失败')
            print('offers',type(exc).__name__)
        # This list includes future numbered games that neither calculator
        # quotes. Reuse its HTML for scores without changing the quote clock.
        schedule = dict(attempted=1)
        try:
            page = await self._page()
            count = pending_schedule.supplement(rows,page,datetime.now(BJ))
            schedule.update(succeeded=1,matched=count)
        except Exception as exc:
            print('pending_schedule',type(exc).__name__)
        providers['pending_schedule'] = feed_state.observation(providers.get('pending_schedule'), **schedule)
        matched = {i for i, row in enumerate(rows) if row.get('sportteryId') and
                   (row.get('day'),row.get('no')) in offers and
                   row['sportteryId'] == offers[(row['day'],row['no'])][1]['sportteryId']}
        for records in results:
            ids = official.apply_results(rows, records, _stamp())
            for i in ids:
                if rows[i].get('saleStatus') == 'closed':
                    rows[i]['officialClosed'] = True
            matched.update(ids)
        official_stats['matched'] = len(matched)
        providers['official_football'] = feed_state.observation(providers.get('official_football'), **official_stats)
        now = datetime.now(BJ)
        for m in rows:
            if m.get('saleEnd') and datetime.fromisoformat(m['saleEnd'])<=now:
                m['selling']=False
        for module,func,label in [('cn_scores','fetch_scores','国内比分'),('live_scores','fetch_live','ESPN 比分'),
                                  ('lineups','fetch_lineups','ESPN 阵容'),('fixture_ranks','fetch_missing','ESPN 排名')]:
            stats={}
            try:
                changed=await getattr(self,func)(deepcopy(rows),stats=stats)
                if not isinstance(changed,list) or [x['id'] for x in changed]!=[x['id'] for x in rows]:
                    raise ValueError('赛事列表身份发生变化')
                rows=changed
            except Exception as exc:
                stats.update(attempted=max(1,stats.get('attempted',0)),succeeded=0,matched=0)
                print(module,type(exc).__name__,flush=True)
            item=feed_state.observation(providers.get(module),**stats)
            providers[module]=item
            if item['status']=='failed':
                warnings.append(label+'未更新')
            elif item['status']=='partial':
                warnings.append(label+'部分请求失败')
        finished=int(datetime.now(BJ).timestamp()*1000)
        for m in rows:
            if m.get('liveStatus')=='live' and finished - (m.get('liveAt') or 0) > 300_000:
                m['liveStatus']='paused'
                m['liveClock']='比分待核实'
                m['score']=None
            if m['hg'] is not None or m.get('liveStatus') in ['live','paused','cancelled']:
                m['selling']=False
            if m.get('saleEnd') and datetime.fromisoformat(m['saleEnd']).timestamp()*1000<=finished:
                m['selling']=False
            if verified and m.get('selling'):
                forecast.captured(m,stamp)
        doc.update(matches=rows,warnings=warnings,checked=finished)
        return doc

    async def _download(self, task):
        code, year = task
        path = f'{year}-{(year + 1) % 100:02d}/{code}.1.json'
        payload = json.loads(await self._get(f'{sources.BASE}/{path}', timeout=14, limit=5_000_000))
        if not isinstance(payload.get('matches'), list) or not payload['matches']:
            raise ValueError(f'{year} {code} 暂无赛程')
        return sources.parse_season(payload, code, year, datetime(1990, 1, 1, tzinfo=BJ))

    async def fetch_history(self, cached):
        """Use the original unattended scheduler policy (no optional metered APIs)."""
        now = datetime.now(BJ)
        year = now.year if now.month >= 7 else now.year - 1
        rows, todo = [], []
        for y in range(year - 2, year + 1):
            for code, (league, _, _) in sources.LEAGUES.items():
                previous = [m for m in cached if m.get('season') == y and m['league'] == league
                            and m['hg'] is not None]
                # Use previous seasons offline unless an archive is incomplete.
                if y < year and len(previous) >= (290 if code in ('de', 'fr') else 365):
                    rows.extend(previous)
                else:
                    todo.append((code, y))
        for offset in range(0, len(todo), 3):
            batch = todo[offset:offset+3]
            results = await asyncio.gather(*(self._download(job) for job in batch), return_exceptions=True)
            for result in results:
                if isinstance(result, BaseException):
                    raise result
                rows.extend(result)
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
                    kickoff = datetime.fromisoformat(m['date']+'T'+m['time']).replace(tzinfo=BJ)
                    if observed <= datetime.now(BJ) and observed < kickoff:
                        current.update({key: m[key] for key in ('odds', 'oddsSource', 'oddsAt', 'oddsBooks') if key in m})
                except (TypeError, ValueError):
                    continue
        when = now.strftime('%Y-%m-%d %H:%M')
        return sources._ordered([m for m in by_id.values() if m['hg'] is not None or
                         (m['id'] in live_ids and m['date'] + ' ' + (m['time'] or '23:59') > when)])

    async def _month(self, task):
        code, month = task
        url = f'{recent.ROOT}/{recent.CODES[code]}/scoreboard?dates={month}&limit=500'
        data = json.loads(await self._get(url, timeout=7))
        if not isinstance(data.get('events'), list):
            raise ValueError('ESPN 未返回比赛列表')
        return recent.parse(data['events'], code)

    async def fetch_recent(self, cached, success):
        by_id = {row['id']: row for row in cached}
        previous = datetime.fromtimestamp(success/1000, timezone.utc).date() if by_id and success else None
        todo = recent._tasks(datetime.now(timezone.utc).date(), previous)
        for offset in range(0, len(todo), 2):
            batch = todo[offset:offset+2]
            results = await asyncio.gather(*(self._month(job) for job in batch), return_exceptions=True)
            for records in results:
                if isinstance(records, BaseException):
                    raise records
                for row in records:
                    by_id[row['id']] = row
        return sources._ordered(by_id.values())


def daily_due(raw, now):
    """Match server.due: refresh after 08:00 Beijing time; retry no more than hourly."""
    providers = raw.get('providers') or {}
    result = []
    for key in ('history', 'recent'):
        state = providers.get(key) or {}
        if (state.get('lastSuccess') or 0)//DAY < now//DAY and now-(state.get('checked') or 0)>=3_600_000:
            result.append(key)
    return result


async def update(raw, history, recent_data, fetch_bytes, *, daily=False):
    """Refresh real fixtures and optionally due league archives. No file or database I/O."""
    job = _Refresh(raw, fetch_bytes)
    if daily:
        providers = raw.setdefault('providers', {})
        for key in daily_due(raw, _stamp()):
            prior = providers.get(key) or {}
            try:
                if key == 'history':
                    rows = await job.fetch_history(history)
                else:
                    rows = await job.fetch_recent(recent_data, prior.get('lastSuccess'))
                if not rows:
                    raise ValueError('无有效赛事')
                if key == 'history':
                    history = rows
                else:
                    recent_data = rows
                providers[key] = feed_state.observation(prior, attempted=1, succeeded=1, matched=len(rows))
            except Exception as exc:
                print(key, type(exc).__name__)
                providers[key] = feed_state.observation(prior, attempted=1)
    # Always request the time-sensitive market last, after any slow archive refresh.
    # Refresh independently from quote freshness, before observing price locks.
    try:
        await match_context.update(raw,fetch_bytes)
    except Exception as exc:
        print('matchInfo',type(exc).__name__)
    return await job.update(raw), history, recent_data


_local_cache = None


def _local_forecasts(rows, queries):
    """Cache only the historical component, never live odds, locks or results.

    Unlike the desktop cache which keys on file mtimes, this survives changes of
    storage format and invalidates for corrections to any training field.
    """
    global _local_cache
    selected = [{k: m[k] for k in ('date', 'league', 'home', 'away')} for m in queries]
    key = hashlib.sha256(database.encode([rows, selected])).digest()
    if _local_cache is None or _local_cache[0] != key:
        _local_cache = (key, causal.predict_many(rows, selected))
    return deepcopy(_local_cache[1])


def build_feed(raw, history, recent_data, now):
    """Build the same fixture feed as database.build, without unused whole-season reports.

    Calls to m0.predict write to raw only if the source was fresh. The UI view
    is separate so rendering cannot erase or replace historical locks.
    """
    now = int(now)
    rows = [m for m in history if m.get('hg') is not None]
    rows.extend(recent.supplement(rows, recent_data))
    queries = [database.canon(m) for m in raw['matches']]
    fields = ('date', 'league', 'home', 'away', 'hg', 'ag')
    rows.extend({k: m[k] for k in fields} for m in queries if m['league'] not in causal.MAJOR
                and m.get('hg') is not None and m.get('ag') is not None)
    published = []
    status = raw.get('providers', {}).get('offers', {}).get('status')
    fresh = status not in ('failed', 'partial')
    for source, query, local in zip(raw['matches'], queries, _local_forecasts(rows, queries)):
        forecast_data, points = m0.predict(query, local, now, source if fresh else None)
        ai = forecast_data if forecast_data.get('algorithm') == m0.VERSION else database.compact(forecast_data)
        view = dict(source, ai=ai, predictionHistory=points)
        for key in ('predictionHistoryKey', m0.KEY, 'locked'):
            view.pop(key, None)
        if view.get('liveStatus') == 'live':
            view['inPlay'] = database.live_forecast(view)
        published.append(view)
    doc = {'fixtures': dict(raw, matches=published)}
    feed = public_matches.payload(doc, now=now)
    return match_context.attach(strategy_service.attach_sources(feed, doc, now),raw)
