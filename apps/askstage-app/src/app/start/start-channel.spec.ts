import { parseStartChannel } from './start-channel';

describe('parseStartChannel', () => {
  it('reads YouTube handles and links', () => {
    for (const raw of [
      '@CreatorName',
      'CreatorName',
      'youtube.com/@CreatorName',
      'https://www.youtube.com/@CreatorName/videos',
      'm.youtube.com/c/CreatorName',
    ]) {
      expect(parseStartChannel(raw, 'youtube')?.channel).toEqual({
        platform: 'youtube',
        handle: '@CreatorName',
        locator: '@CreatorName',
        url: 'https://www.youtube.com/@CreatorName',
      });
    }
  });

  it('reads a YouTube channel ID link', () => {
    const id = 'UC' + 'a'.repeat(22);
    expect(
      parseStartChannel(`https://youtube.com/channel/${id}`, 'twitch')?.channel,
    ).toMatchObject({ platform: 'youtube', handle: id, locator: id });
  });

  it('reads Twitch links, and bare names when Twitch is chosen', () => {
    for (const raw of ['twitch.tv/TheCreator', '@thecreator', 'TheCreator']) {
      const platform = raw.includes('twitch.tv') ? 'youtube' : 'twitch';
      expect(parseStartChannel(raw, platform)?.channel).toEqual({
        platform: 'twitch',
        handle: 'thecreator',
        locator: 'thecreator',
        url: 'https://www.twitch.tv/thecreator',
      });
    }
  });

  it('says nothing for empty input', () => {
    expect(parseStartChannel('  ', 'youtube')).toBeUndefined();
  });

  it('explains what it cannot read', () => {
    expect(parseStartChannel('ab', 'youtube')?.problem).toMatch(/3 to 30/);
    expect(parseStartChannel('abc', 'twitch')?.problem).toMatch(/4 to 25/);
    expect(parseStartChannel('vimeo.com/someone', 'youtube')?.problem).toMatch(
      /channel link/,
    );
    expect(
      parseStartChannel('youtube.com/watch?v=abc', 'youtube')?.problem,
    ).toMatch(/own link/);
    expect(parseStartChannel('two words', 'youtube')?.problem).toMatch(
      /channel link/,
    );
    // A stray "%" is a problem, not a crash (Neon review).
    expect(
      parseStartChannel('youtube.com/@100%real', 'youtube')?.problem,
    ).toMatch(/channel link/);
  });
});
