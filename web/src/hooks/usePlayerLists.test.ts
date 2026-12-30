import { describe, expect, it } from 'bun:test';

import { buildPlayerLists } from './usePlayerLists';

describe('buildPlayerLists', () => {
  it('cross-references online status, sorts whitelist/ops, and filters by search', () => {
    const result = buildPlayerLists(
      [{ name: 'Steve', id: 'uuid-steve' }],
      [
        { name: 'Alex', uuid: 'uuid-alex' },
        { name: 'Steve', uuid: 'uuid-steve' },
      ],
      [{ name: 'Griefer', uuid: 'uuid-griefer', reason: 'Spam' }],
      [{ ip: '192.0.2.10', reason: 'Bot' }],
      '',
      [
        { name: 'Alex', uuid: 'uuid-alex' },
        { name: 'Steve', uuid: 'uuid-steve' },
      ],
    );

    expect(result.filteredOnlineItems).toHaveLength(1);
    expect(result.filteredOperatorItems.map((item) => item.name)).toEqual([
      'Steve',
      'Alex',
    ]);
    expect(result.filteredOperatorItems[0]?.isOnline).toBe(true);
    expect(result.filteredOperatorItems[1]?.isOnline).toBe(false);
    expect(result.filteredWhitelistItems.map((item) => item.name)).toEqual([
      'Steve',
      'Alex',
    ]);
    expect(result.filteredBannedItems).toHaveLength(2);
    expect(result.whitelistNameSet.has('steve')).toBe(true);
    expect(result.operatorUuidSet.has('uuid-alex')).toBe(true);

    const searched = buildPlayerLists(
      [{ name: 'Steve', id: 'uuid-steve' }],
      [{ name: 'Alex', uuid: 'uuid-alex' }],
      [{ name: 'Griefer', uuid: 'uuid-griefer', reason: 'Spam' }],
      [{ ip: '192.0.2.10', reason: 'Bot' }],
      'griefer',
      [{ name: 'Alex', uuid: 'uuid-alex' }],
    );
    expect(searched.filteredOnlineItems).toHaveLength(0);
    expect(searched.filteredOperatorItems).toHaveLength(0);
    expect(searched.filteredWhitelistItems).toHaveLength(0);
    expect(searched.filteredBannedItems).toHaveLength(1);
  });
});
