// Plugins: api.holyarrs.com/addons/plugins/ - the lists, blocklist, plugin files,
// logos and developer pictures (images/), source archives (source/) and stats.json.
// The name of the plugin comes from its download address, so a new plugin is
// counted without any change here.
import { countDownload, addonsPath, served } from '../../shared/core.js';

const RE = /^\/plugins\/([a-z0-9][a-z0-9-]{0,63})\/[^/]+\/(?:[^/]+\/)?plugin$/;

export function classify(path) {
  const m = path.match(RE);
  return m ? { key: m[1] } : null;
}

const API_FILE = /^\/(?:plugins[a-z0-9-]*\.json|blocklist\.json|block-reasons\.txt|(?:plugins|images|source)\/.+)$/;

export default {
  async fetch(request, env, ctx) {
    const url = new URL(request.url);
    const sub = addonsPath(url, 'plugins');
    if (sub === null) return new Response('Not found', { status: 404 });
    // stats.json is built by holyarrs-counter (service binding, no public route of its own).
    if (sub === '/stats.json') return env.STATS.fetch(request);
    if (!API_FILE.test(sub)) return new Response('Not found', { status: 404 });
    url.pathname = sub;
    const res = await served(env.FILES, sub.slice(1), request, ctx, /^\/(?:plugins|source)\//.test(sub));
    const hit = res.status === 200 && classify(url.pathname);
    if (hit) {
      await countDownload({ request, url, env, seen: [env.COUNTER, 'seen'], store: [env.COUNTER, 'all'], key: hit.key }).catch(() => {});
    }
    return res;
  },
};
