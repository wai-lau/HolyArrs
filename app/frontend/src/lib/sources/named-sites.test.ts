import { describe, expect, it } from 'vitest';
import { emptyForm, formBody, freeleechKnown, keySiteOf, pickSite, switchFormat, tokenSite, signInGaps, fieldName, shortName, twoStep, typedSecret, secretState, type SourceForm } from './api.ts';
import { siteList, type BuiltInSite } from './site-list.svelte.ts';

const named = (uses: 'newznab' | 'unit3d'): BuiltInSite => ({ id: `n-${uses}`, name: uses, url: 'https://named.test', private: true, sign_in: 'key', uses, kinds: ['movie'], gap_ms: 1000, per_hour: 60, timeout_ms: 5000 });

describe('named sites', () => {
	it('a Newznab one is Usenet with no torrent fields; a UNIT3D one is a torrent that knows freeleech', () => {
		siteList.sites = [named('newznab'), named('unit3d')];
		const f = emptyForm();
		f.format = 'site';
		f.seed_ratio = 2;
		pickSite(f, 'n-newznab');
		expect([formBody(f).protocol, formBody(f).min_seeders, (formBody(f).limits as Record<string, unknown>).seed_goal, freeleechKnown(f)]).toEqual(['usenet', 0, {}, false]);
		pickSite(f, 'n-unit3d');
		expect([formBody(f).protocol, freeleechKnown(f)]).toEqual(['torrent', true]);
		siteList.sites = null;
	});

	it('the kind of download follows the kind of feed, there and back', () => {
		siteList.sites = [named('newznab')];
		const f = emptyForm();
		switchFormat(f, 'site');
		pickSite(f, 'n-newznab');
		const seen = [f.protocol];
		for (const to of ['torznab', 'site'] as const) {
			switchFormat(f, to);
			seen.push(f.protocol);
		}
		expect(seen).toEqual(['usenet', 'torrent', 'usenet']);
		siteList.sites = null;
	});

	it('a key typed for one site is not carried to another one', () => {
		siteList.sites = [named('newznab'), { ...named('unit3d'), sign_in: 'none' }];
		const f = emptyForm();
		f.format = 'site';
		pickSite(f, 'n-newznab');
		f.api_key = 'mine';
		pickSite(f, 'n-newznab');
		expect(f.api_key).toBe('mine');
		pickSite(f, 'n-unit3d');
		expect(formBody(f).api_key).toBe('');
		siteList.sites = null;
	});

	it('a feed typed by hand after picking a site has none of that site\'s words', () => {
		siteList.sites = [named('unit3d')];
		const f = emptyForm();
		switchFormat(f, 'site');
		pickSite(f, 'n-unit3d');
		expect(keySiteOf(f)?.id).toBe('n-unit3d');
		switchFormat(f, 'rss');
		expect(keySiteOf(f)).toBeUndefined();
		expect(keySiteOf({ ...f, named_site: 'n-unit3d' })?.id).toBe('n-unit3d');
		siteList.sites = null;
	});
});

describe('a site with a password', () => {
	const site: BuiltInSite = { ...named('unit3d'), id: 'pw', uses: undefined, sign_in: 'password', second_name: 'PIN' };
	it('sends user name, password and second secret, or only the cookie', () => {
		siteList.sites = [site];
		const f = emptyForm();
		switchFormat(f, 'site');
		pickSite(f, 'pw');
		Object.assign(f, { site_user: ' me ', api_key: ' made up ', site_secret: '1' });
		expect(formBody(f)).toMatchObject({ site_login: 'passkey', site_user: 'me', api_key: ' made up ', site_secret: '1' });
		f.site_login = 'cookie';
		expect(formBody(f)).toMatchObject({ site_login: 'cookie', site_agent: '' });
		expect(Object.keys(formBody(f)).filter((k) => ['site_user', 'site_secret'].includes(k))).toEqual([]);
		siteList.sites = null;
	});

	it('takes the saved second secret away only when its box is emptied', () => {
		siteList.sites = [site];
		const saved = { site_secret: 'masked' };
		const f: SourceForm = { ...emptyForm(), format: 'site', site: 'pw', site_secret: 'masked' };
		const sent = () => Object.entries(formBody(f, saved)).filter(([k]) => k.includes('site_secret'));
		expect(sent()).toEqual([['site_secret', 'masked']]);
		f.site_secret = '';
		expect(sent()).toEqual([['clear_site_secret', true]]);
		expect(formBody(f, {})).not.toHaveProperty('clear_site_secret');
		expect(formBody(f)).not.toHaveProperty('clear_site_secret');
		// Only spaces are an empty box too.
		f.site_secret = '  ';
		expect(sent()).toEqual([['clear_site_secret', true]]);
		expect(formBody(f)).not.toHaveProperty('site_secret');
		f.site_login = 'cookie';
		expect(sent()).toEqual([]);
		siteList.sites = null;
	});

	it('names the box a save would fail on, before it is sent', () => {
		siteList.sites = [site, { ...site, id: 'az', uses: 'avistaz', second_name: 'PID' }];
		const saved = { url: 'https://a.test', api_key: 'masked', site_secret: 'masked' };
		const form = (over: Partial<SourceForm>): SourceForm => ({ ...emptyForm(), format: 'site', site: 'pw', url: 'https://a.test', api_key: 'masked', site_secret: 'masked', ...over });
		expect(signInGaps(form({}), saved)).toEqual({});
		// Another path on the same host keeps what is saved.
		expect(signInGaps(form({ url: 'https://a.test/x' }), saved)).toEqual({});
		expect(signInGaps(form({ url: 'https://b.test' }), saved)).toEqual({ password: 'moved', second: 'again' });
		// The same host in capitals is no move.
		expect(signInGaps(form({ url: 'https://A.TEST' }), saved)).toEqual({});
		expect(signInGaps(form({ url: 'https://b.test', site: 'az' }), saved)).toEqual({ password: 'moved', second: 'moved' });
		expect(signInGaps(form({ url: 'https://b.test', api_key: 'new', site_secret: '' }), saved)).toEqual({});
		// An address that can't be read is not a move.
		expect(signInGaps(form({ url: 'a.test' }), saved)).toEqual({});
		expect(signInGaps(form({ site_secret: '' }), saved)).toEqual({});
		expect(signInGaps(form({ url: 'https://b.test', site_login: 'cookie' }), saved)).toEqual({});
		// A saved cookie is no password: switching to one asks for it.
		const cookie = { url: 'https://a.test', api_key: 'masked', site_login: 'cookie' };
		expect(signInGaps(form({ api_key: '', site_secret: '' }), cookie)).toEqual({ password: 'needed' });
		expect(signInGaps(form({ api_key: 'new', site_secret: '' }), cookie)).toEqual({});
		expect(signInGaps(form({ url: 'https://b.test', api_key: '', site_secret: '' }), cookie)).toEqual({ password: 'needed' });
		// A site that can't sign in without its second secret.
		expect(signInGaps(form({ site: 'az', site_secret: ' ' }), saved)).toEqual({ second: 'needed' });
		expect(signInGaps(form({ site: 'az', site_secret: '', api_key: 'typed' }))).toEqual({ second: 'needed' });
		expect(signInGaps(form({ site: 'az', site_secret: '' }), { url: 'https://a.test', api_key: 'masked' })).toEqual({});
		expect(signInGaps(form({ site: 'az', site_secret: '', api_key: '' }))).toEqual({});
		siteList.sites = null;
	});

	it('takes the dots of a saved secret out of a changed box, and says what the box holds', () => {
		for (const [typed, kept] of [['••••••••', '••••••••'], ['••••••••NEW', 'NEW'], ['N••••••••', 'N'], ['•••••••', ''], ['NEW', 'NEW']]) expect(typedSecret(typed, '••••••••')).toBe(kept);
		expect(typedSecret('a•b')).toBe('a•b');
		expect([secretState('x'), secretState('••', '••'), secretState('new', '••'), secretState(' ', '••')]).toEqual(['none', 'saved', 'new', 'empty']);
	});

	it('names a box without the bracket that explains it', () => {
		expect([shortName('Alt 2FA Token (only with 2FA on)'), shortName('PIN (4 digits)'), shortName('(2FA)'), shortName()]).toEqual(['Alt 2FA Token', 'PIN (4 digits)', '(2FA)', '']);
		expect([fieldName('passkey'), fieldName('PID'), fieldName()]).toEqual(['Passkey', 'PID', '']);
		expect([twoStep('Alt 2FA Token (only with 2FA on)'), twoStep('PIN'), twoStep('PID')]).toEqual([true, false, false]);
	});

	it('forgets the second secret when another site is picked', () => {
		siteList.sites = [site, { ...site, id: 'other' }];
		const f = emptyForm();
		pickSite(f, 'pw');
		f.site_secret = 'typed';
		pickSite(f, 'pw');
		expect(f.site_secret).toBe('typed');
		pickSite(f, 'other');
		expect(f.site_secret).toBe('');
		siteList.sites = null;
	});

	it('an AvistaZ site is a torrent site that knows freeleech and takes no cookie', () => {
		siteList.sites = [{ ...site, id: 'az', uses: 'avistaz', second_name: 'PID' }, site];
		const f = emptyForm();
		switchFormat(f, 'site');
		pickSite(f, 'az');
		Object.assign(f, { site_user: 'me', api_key: 'made up', site_secret: 'p' });
		expect(formBody(f)).toMatchObject({ protocol: 'torrent', site: 'az', site_login: 'passkey', site_user: 'me', site_secret: 'p' });
		expect([freeleechKnown(f), tokenSite('az'), tokenSite('pw')]).toEqual([true, true, false]);
		siteList.sites = null;
	});
});
