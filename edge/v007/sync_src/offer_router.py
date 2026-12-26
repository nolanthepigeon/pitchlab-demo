"""Join current offers before markets.merge. Cached prices are never a live source."""
from collections import Counter
from datetime import datetime, timedelta
import fixture_ranks
import markets
import official_football as official
import official_market

PLAYS = {key for key, _ in markets.ORDER.values()}


def _slot(row):
    return row.get('day'), row.get('no')


def _same(a, b):
    return (_slot(a) == _slot(b) and a.get('date') == b.get('date') and
            str(a.get('time'))[:5] == str(b.get('time'))[:5] and
            all(official._name(a.get(k)) == official._name(b.get(k)) for k in ('home', 'away')))


def _read(item, fallback, now):
    try:
        row = official_market.event(item, fallback, now)
        if row:
            kickoff = datetime.fromisoformat(row['date']+'T'+row['time']).replace(tzinfo=markets.BJ)
            if now - timedelta(days=1) <= kickoff <= now + timedelta(days=21):
                return row
    except (KeyError, TypeError, AttributeError, ValueError, OverflowError):
        return None


def primary(items, now):
    # A repeated vendor id or lottery number is ambiguous, even if one has prices.
    valid = [(item, _read(item, None, now)) for item in items if isinstance(item, dict)]
    ids = Counter(row['sportteryId'] for _, row in valid if row)
    slots = Counter(_slot(row) for _, row in valid if row)
    return {_slot(row): (item, row) for item, row in valid
            if row and ids[row['sportteryId']] == slots[_slot(row)] == 1}


def needs_backup(offers, previous, now):
    if not offers:
        return True
    for old in previous:
        if old.get('hg') is not None or old.get('liveStatus') == 'cancelled':
            continue
        if _slot(old) not in offers and old.get('date', '') >= now.date().isoformat():
            return True
    for _, row in offers.values():
        if len(row.get('teamRanks') or {}) < 2 or set(row['prices']) != PLAYS:
            return True
        if row.get('saleStatus') == 'unknown' or not row.get('saleEnd'):
            return True
    return False


def combined(offers, backup, previous, now):
    counts = Counter(map(_slot, backup))
    extras = {_slot(row): row for row in backup if counts[_slot(row)] == 1}
    fresh = []
    for slot, (item, row) in offers.items():
        other = extras.pop(slot, None)
        item = dict(item, businessDate=row['day'], matchNumStr=row['no'])
        if other and official._identity(other, item, offer=True):
            row = _read(item, other, now) or row
        # A scheduled game can precede its first quote. The short names on the
        # calculator may differ from the full names on the numbered scoreboard.
        scheduled = [old for old in previous if old.get('source') == fixture_ranks.SCORES
                     and old.get('saleStatus') == 'pending' and _slot(old) == slot]
        if scheduled:
            if len(scheduled) != 1 or not official._identity(scheduled[0], item, offer=True):
                continue
            row = dict(row, home=scheduled[0]['home'], away=scheduled[0]['away'])
        fresh.append(dict(row))
    for row in extras.values():
        fresh.append(dict(row, quoteSources={k: fixture_ranks.OFFERS for k in row['prices']}))

    ready = []
    for row in fresh:
        if row.get('sportteryId'):
            status = row['saleStatus']
            row['officialSaleBlock'] = status if status in ('closed', 'paused', 'pending') else None
        hits = [old for old in previous if _same(old, row)]
        if len(hits) > 1:
            continue
        if hits:
            old = hits[0]
            if (row.get('sportteryId') and old.get('sportteryId') and
                    str(old['sportteryId']) != row['sportteryId']):
                continue
            # The first 500 id forms part of V007's prediction key. A later
            # link is only used for verifying incoming score data.
            for key in ('home', 'away', 'league', 'time'):
                row[key] = old[key]
            if not old.get('mid') and row.get('mid'):
                row['linked500'] = row['mid']
            row['mid'] = old.get('mid')
            if not row.get('sportteryId') and old.get('officialSaleBlock'):
                row.update(selling=False, saleStatus=old['officialSaleBlock'])
            if old.get('officialClosed'):
                row.update(selling=False, saleStatus='closed')
        if row.get('selling') and (not row.get('saleEnd') or datetime.fromisoformat(row['saleEnd']) <= now):
            row.update(selling=False, saleStatus='closed')
        ready.append(row)
    return ready
