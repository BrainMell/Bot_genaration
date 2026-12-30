const express = require('express');
const puppeteer = require('puppeteer-core');
require('dotenv').config();

const app = express();
const port = process.env.SCRAPER_PORT || 7861;

let browser;
let browserlessKeys = [];
let currentKeyIndex = 0;
let keyFailures = new Map();

function initKeys() {
    if (browserlessKeys.length === 0 && process.env.BROWSERLESS_TOKEN) {
        browserlessKeys = process.env.BROWSERLESS_TOKEN.split(',').map(k => k.trim()).filter(k => k !== '');
    }
}

async function getBrowser() {
    if (browser && browser.connected) return browser;
    initKeys();

    if (browserlessKeys.length > 0) {
        let attempts = 0;
        while (attempts < browserlessKeys.length) {
            const token = browserlessKeys[currentKeyIndex];
            const failures = keyFailures.get(token) || 0;

            if (failures >= 3 && browserlessKeys.length > 1) {
                console.log(`[SCRAPER] ⚠️ Key ${currentKeyIndex + 1} has ${failures} failures, skipping...`);
                currentKeyIndex = (currentKeyIndex + 1) % browserlessKeys.length;
                attempts++;
                continue;
            }

            console.log(`[SCRAPER] Connecting to Browserless.io (Key ${currentKeyIndex + 1}/${browserlessKeys.length})...`);
            try {
                browser = await puppeteer.connect({
                    browserWSEndpoint: `wss://production-sfo.browserless.io/chromium?token=${token}`,
                    defaultViewport: null
                });

                keyFailures.set(token, 0); // Reset failures on success

                browser.on('disconnected', () => {
                    console.log('[SCRAPER] Browser disconnected.');
                    browser = null;
                });

                return browser;
            } catch (err) {
                console.error(`[SCRAPER] ❌ Connection failed on Key ${currentKeyIndex + 1}:`, err.message);
                keyFailures.set(token, (keyFailures.get(token) || 0) + 1);
                currentKeyIndex = (currentKeyIndex + 1) % browserlessKeys.length;
                attempts++;
            }
        }
        console.error('[SCRAPER] All Browserless keys failed or are exhausted. Falling back to local...');
    } else {
        console.log('[SCRAPER] No BROWSERLESS_TOKEN found. Launching local Chromium...');
    }

    // Fallback to local
    browser = await puppeteer.launch({
        executablePath: process.env.CHROME_PATH || '/usr/bin/google-chrome-stable',
        headless: 'new',
        args: ['--no-sandbox', '--disable-setuid-sandbox', '--disable-dev-shm-usage']
    });

    browser.on('disconnected', () => {
        console.log('[SCRAPER] Local browser disconnected.');
        browser = null;
    });

    return browser;
}

// Sets a realistic user agent + headers on every page to avoid bot detection
async function setupPage(browser) {
    const page = await browser.newPage();
    await page.setUserAgent(
        'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36'
    );
    await page.setExtraHTTPHeaders({
        'Accept-Language': 'en-US,en;q=0.9',
        'Accept': 'text/html,application/xhtml+xml,application/xml;q=0.9,image/webp,*/*;q=0.8',
        'sec-ch-ua': '"Chromium";v="124", "Google Chrome";v="124"',
        'sec-ch-ua-mobile': '?0',
        'sec-ch-ua-platform': '"Windows"',
    });
    return page;
}

app.get('/health', (req, res) => {
    res.json({ status: 'ready', engine: 'puppeteer' });
});

// API Router for proxied requests
const api = express.Router();
app.use('/api/scrape', api);

// ── Pinterest Scraper (Bing Images backend) ───────────────────────────
// 2026-10-11 REBUILD (owner: ".j s image search is broken"):
// The old route drove Pinterest's search page through a Browserless.io
// cloud browser. The BROWSERLESS_TOKEN became INVALID ("Invalid API key"
// from /meta), puppeteer.connect() loops connect->disconnected forever,
// and the local-Chrome fallback can't help because Chrome is not
// installed on this box. Result: every .j s / .j img search returned 0
// images after a 16-18s stall.
// Pinterest's own JSON API is 403 for datacenter IPs, but Bing Images
// serves full-resolution results (including i.pinimg.com originals) to
// plain HTTP requests. This route now scrapes Bing directly: no browser,
// no external key, ~1s latency. Response shape is unchanged
// ({ images: [url...], count }) so the Go proxy and bot code need
// no edits.
//
// 2026-10-11 UPDATE (owner: "shuffle it around a bit so that each search
// doesn't look the same like the old system used to"): fetch ~3x the
// requested count, then Fisher-Yates shuffle and slice. The old browser
// scrape had natural run-to-run variety (live page timing/personalization);
// Bing serves a stable ranked list, so without the shuffle every ".j s goku"
// returned the SAME stickers every time. Now each search mixes fresh picks.
api.get('/pinterest', async (req, res) => {
    const { query, count = 10 } = req.query;
    if (!query) return res.status(400).json({ error: 'Query required' });

    const maxCount = Math.min(parseInt(count) || 10, 60);
    console.log(`[Pinterest-via-Bing] Searching: \`${query}\` (count=${maxCount})`);

    const UA = 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36';
    const HEADERS = {
        'User-Agent': UA,
        'Accept': 'text/html,application/xhtml+xml,application/xml;q=0.9,image/webp,*/*;q=0.8',
        'Accept-Language': 'en-US,en;q=0.9',
    };

    // Bing HTML escapes the embedded JSON with HTML entities. Extract the
    // full-resolution original image URLs ("murl") from each results page.
    function extractMurls(html) {
        const unescaped = html
            .replace(/&quot;/g, '"')
            .replace(/&#39;/g, "'")
            .replace(/&amp;/g, '&')
            .replace(/&lt;/g, '<')
            .replace(/&gt;/g, '>');
        const urls = [];
        const re = /"murl":"(https?:\/\/[^"]+?)"/g;
        let m;
        while ((m = re.exec(unescaped)) !== null) {
            urls.push(m[1]);
        }
        return urls;
    }

    // 2026-12-12 RELEVANCE FIX (owner: ".g s sticker/image search gives wrong results"):
    // The old route shuffled a 3x pool pulled from 4 Bing pages of GENERIC web
    // images, so deep low-ranked, off-topic hits were mixed into every pack.
    // Now: (1) Pinterest-only pass first (site:pinterest.com), (2) generic
    // Bing only tops up if Pinterest alone cannot fill the count, (3) shuffle
    // stays inside the top-ranked window (count + small margin), never the tail.
    function fetchPool(q, want) {
        return (async () => {
            const out = [];
            const MAX_PAGES = 3;
            const PER_PAGE = 35;
            for (let page = 0; page < MAX_PAGES && out.length < want; page++) {
                const first = page * PER_PAGE + 1;
                const searchURL = `https://www.bing.com/images/search?q=${encodeURIComponent(q)}&first=${first}&count=${PER_PAGE}&form=HDRSC2`;
                const response = await fetch(searchURL, { headers: HEADERS, signal: AbortSignal.timeout(20000) });
                if (!response.ok) throw new Error(`Bing HTTP ${response.status}`);
                const murls = extractMurls(await response.text());
                if (murls.length === 0) break;
                for (const u of murls) {
                    if (!/^https:\/\//i.test(u)) continue;
                    out.push(u);
                    if (out.length >= want) break;
                }
            }
            return out;
        })();
    }

    try {
        const seen = new Set();
        const take = (list, into) => { for (const u of list) { if (!seen.has(u)) { seen.add(u); into.push(u); } } };
        // window = requested count plus a modest margin for variety
        const windowSize = Math.min(maxCount + Math.max(6, Math.ceil(maxCount * 0.5)), 60);

        const pinPool = [];
        try { take(await fetchPool('site:pinterest.com ' + query, windowSize), pinPool); }
        catch (e) { console.warn('[Pinterest-via-Bing] pinterest pass failed:', e.message); }

        let images;
        if (pinPool.length >= maxCount) {
            images = pinPool;
        } else {
            const topUp = [];
            take(await fetchPool(query, windowSize), topUp);
            images = pinPool.concat(topUp); // pinterest hits keep priority, generic fills the rest
        }
        images = images.slice(0, windowSize);

        // Shuffle within the pinterest tier and the top-up tier separately so
        // relevance order between tiers is preserved.
        const shuffle = (arr) => { for (let i = arr.length - 1; i > 0; i--) { const j = Math.floor(Math.random() * (i + 1)); [arr[i], arr[j]] = [arr[j], arr[i]]; } return arr; };
        const pinCount = Math.min(pinPool.length, images.length);
        images = shuffle(images.slice(0, pinCount)).concat(shuffle(images.slice(pinCount)));
        const picked = images.slice(0, maxCount);

        console.log(`[Pinterest-via-Bing] Pool ${images.length} (pinterest=${pinPool.length}) -> picked ${picked.length}`);
        res.json({ images: picked, count: picked.length });
    } catch (err) {
        console.error('[Pinterest-via-Bing] Error:', err.message);
        res.status(500).json({ error: err.message });
    }
});

// ── PornPics Scraper ──────────────────────────────────────────────────
// Uses direct HTTP fetch - site blocks Chrome from datacenter IPs but
// accepts plain requests with proper headers.
api.get('/pornpics', async (req, res) => {
    const { query, count = 10 } = req.query;
    if (!query) return res.status(400).json({ error: 'Query required' });

    const maxCount = parseInt(count);
    const searchURL = `https://www.pornpics.com/?q=${encodeURIComponent(query)}`;
    console.log(`[PornPics] Fetching: ${searchURL}`);

    try {
        const response = await fetch(searchURL, {
            headers: {
                'User-Agent': 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36',
                'Accept': 'text/html,application/xhtml+xml,application/xml;q=0.9,image/webp,*/*;q=0.8',
                'Accept-Language': 'en-US,en;q=0.9',
                'Cache-Control': 'no-cache',
            },
            signal: AbortSignal.timeout(30000),
        });

        if (!response.ok) throw new Error(`HTTP ${response.status}`);

        const html = await response.text();
        const images = [];
        const seen = new Set();

        // pornpics stores image URLs in data-src on lazy-loaded imgs
        const regex = /data-src="(https?:\/\/[^"]+\.(?:jpg|jpeg|png))"/gi;
        let match;
        while ((match = regex.exec(html)) !== null) {
            const url = match[1];
            if (!seen.has(url) && !url.includes('logo') && !url.includes('icon')) {
                seen.add(url);
                images.push(url);
            }
            if (images.length >= maxCount) break;
        }

        // Fallback 1: src attributes with cdn in URL (covers cdni.pornpics.com)
        if (images.length === 0) {
            const fallback = /src="(https?:\/\/[^"]*(?:cdn|pornpics)[^"]*\.(?:jpg|jpeg|png))"/gi;
            while ((match = fallback.exec(html)) !== null) {
                const url = match[1];
                if (!seen.has(url) && !url.includes('logo') && !url.includes('icon') && !url.includes('favicon')) {
                    seen.add(url);
                    images.push(url);
                }
                if (images.length >= maxCount) break;
            }
        }

        // Fallback 2: any https image URL on pornpics CDN domains
        if (images.length === 0) {
            const fallback2 = /https?:\/\/(?:cdni?|static)\.pornpics\.com\/[^"'\s<>]+\.(?:jpg|jpeg|png)/gi;
            while ((match = fallback2.exec(html)) !== null) {
                const url = match[0];
                if (!seen.has(url) && !url.includes('logo') && !url.includes('icon') && !url.includes('favicon')) {
                    seen.add(url);
                    images.push(url);
                }
                if (images.length >= maxCount) break;
            }
        }

        console.log(`[PornPics] Found ${images.length} images`);
        res.json({ images, count: images.length });
    } catch (err) {
        console.error('[PornPics] Error:', err.message);
        res.status(500).json({ error: err.message });
    }
});

// ── Rule34 Deep Scraper ──────────────────────────────────────────────────
api.get(['/rule34', '/rule34/deep'], async (req, res) => {
    const { query, count = 10 } = req.query;
    if (!query) return res.status(400).json({ error: 'Query required' });

    try {
        const b = await getBrowser();
        const page = await setupPage(b);
        const tag = query.trim().replace(/\s+/g, '_');
        const searchURL = `https://rule34.xxx/index.php?page=post&s=list&tags=${encodeURIComponent(tag)}`;
        
        console.log(`[Rule34] Deep Scrape: ${searchURL}`);
        await page.goto(searchURL, { waitUntil: 'networkidle2', timeout: 60000 });

        const postURLs = await page.evaluate((maxCount) => {
            const links = document.querySelectorAll('.thumb a');
            return Array.from(links)
                .slice(0, maxCount)
                .map(l => l.href);
        }, parseInt(count));

        const images = [];
        for (const postURL of postURLs) {
            await page.goto(postURL, { waitUntil: 'networkidle2', timeout: 30000 });
            const src = await page.evaluate(() => {
                const img = document.querySelector('#image');
                if (img) return img.src;
                const vid = document.querySelector('video source');
                if (vid) return vid.src;
                const meta = document.querySelector('meta[property="og:image"]');
                if (meta) return meta.content;
                return null;
            });
            if (src) images.push(src);
        }

        await page.close();
        res.json({ images, count: images.length });
    } catch (err) {
        console.error('[Rule34] Error:', err.message);
        res.status(500).json({ error: err.message });
    }
});

// ── Powerscale Search ──────────────────────────────────────────────────
// Uses Fandom's MediaWiki API instead of scraping the search page -
// much more reliable, no browser needed, returns clean JSON.
api.get('/powerscale', async (req, res) => {
    const { query } = req.query;
    if (!query) return res.status(400).json({ error: 'Query required' });

    console.log(`[Powerscale] Searching API for: ${query}`);

    try {
        const apiURL = `https://vsbattles.fandom.com/api.php?action=opensearch&search=${encodeURIComponent(query)}&limit=10&namespace=0&format=json`;
        const response = await fetch(apiURL, {
            headers: {
                'User-Agent': 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36',
                'Accept': 'application/json',
            },
            signal: AbortSignal.timeout(15000),
        });

        if (!response.ok) throw new Error(`Fandom API returned HTTP ${response.status}`);

        // opensearch format: [query, [titles], [descriptions], [urls]]
        const data = await response.json();
        const titles = data[1] || [];
        const urls = data[3] || [];

        const junk = ['Special:', 'Category:', 'Talk:', 'User:', 'File:', 'Template:'];
        let characters = titles
            .map((name, i) => ({ id: i + 1, name, url: urls[i] }))
            .filter(c => c.url && c.url.includes('/wiki/') && !junk.some(j => c.url.includes(j)));

        // ── FIX 2026-10-11: drop disambiguation pages from results ──────
        // Picking one used to return "This article is a disambiguation page"
        // with zero stats. One batched api.php categories call covers the
        // whole result set.
        try {
            if (characters.length) {
                const __wikiTitles = characters.map(c => {
                    try { return decodeURIComponent(c.url.split('/wiki/')[1]).replace(/_/g, ' '); }
                    catch (e) { return (c.name || '').replace(/_/g, ' '); }
                });
                const catURL = 'https://vsbattles.fandom.com/api.php?action=query&prop=categories&cllimit=max&clshow=!hidden&format=json&titles=' + encodeURIComponent(__wikiTitles.join('|'));
                const catRes = await fetch(catURL, {
                    headers: { 'User-Agent': 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/124.0.0.0 Safari/537.36 wa-jake-bot/1.0', 'Accept': 'application/json' },
                    signal: AbortSignal.timeout(10000),
                });
                if (catRes.ok) {
                    const catData = await catRes.json();
                    const disambig = new Set();
                    for (const p of Object.values((catData && catData.query && catData.query.pages) || {})) {
                        if ((p.categories || []).some(c => /disambiguation/i.test(c.title || ''))) {
                            disambig.add((p.title || '').toLowerCase());
                        }
                    }
                    if (disambig.size) {
                        const before = characters.length;
                        characters = characters.filter(c => !disambig.has((c.name || '').toLowerCase()));
                        console.log('[Powerscale] Disambiguation filter: ' + (before - characters.length) + ' dropped, ' + characters.length + ' left');
                    }
                }
            }
        } catch (catErr) {
            console.error('[Powerscale] Category check failed (keeping unfiltered):', catErr.message);
        }
        if (!characters.length) {
            // every hit was a disambiguation page — restore the raw list;
            // the Node side now answers with a friendly pick-again prompt
            characters = titles
                .map((name, i) => ({ id: i + 1, name, url: urls[i] }))
                .filter(c => c.url && c.url.includes('/wiki/') && !junk.some(j => c.url.includes(j)));
        } else {
            characters = characters.map((c, i) => ({ ...c, id: i + 1 }));
        }

        console.log(`[Powerscale] Found ${characters.length} results`);

        if (characters.length === 0) {
            return res.status(404).json({ error: `No results found for '${query}'` });
        }

        res.json({ characters });
    } catch (err) {
        console.error('[Powerscale] Error:', err.message);
        res.status(500).json({ error: err.message });
    }
});


// ── FIX 2026-09-16: Cloudflare-proof VS Battles extraction ────────────
// vsbattles.fandom.com/wiki/* now serves a Cloudflare "Just a moment..."
// interstitial to headless browsers, so the old puppeteer scrape silently
// returned empty fields. api.php is exempt and returns the full rendered
// HTML - extract from that first; the browser path below stays as fallback.
function vsbDecodeEntities(s) {
    return String(s || '')
        .replace(/&#x([0-9a-fA-F]+);/g, (_, h) => { try { return String.fromCodePoint(parseInt(h, 16)); } catch (e) { return ' '; } })
        .replace(/&#(\d+);/g, (_, d) => { try { return String.fromCodePoint(parseInt(d, 10)); } catch (e) { return ' '; } })
        .replace(/&nbsp;|&#160;/g, ' ')
        .replace(/&amp;/g, '&')
        .replace(/&quot;/g, '"')
        .replace(/&#0?39;|&apos;/g, "'")
        .replace(/&lt;/g, '<')
        .replace(/&gt;/g, '>');
}

function vsbExtractFromHtml(html, pageName, pageUrl) {
    let body = html;
    const ci = html.indexOf('id="mw-content-text"');
    if (ci !== -1) body = html.slice(ci);

    // image: infobox thumbnail first, else first clean static.wikia image
    let imageURL = '';
    const thumbA = /<img[^>]+(?:data-src|src)="([^"]+)"[^>]*class="[^"]*pi-image-thumbnail[^"]*"/i.exec(body);
    const thumbB = /<img[^>]+class="[^"]*pi-image-thumbnail[^"]*"[^>]*(?:data-src|src)="([^"]+)"/i.exec(body);
    const mimg = thumbA || thumbB;
    if (mimg) imageURL = mimg[1];
    if (!imageURL) {
        // Prefer a reasonably-sized infobox image: skip icons/sprites/logos and
        // tiny images (tabber form icons are often <100px wide).
        const allRe = /<img[^>]+(?:data-src|src)="(https:\/\/static\.wikia\.nocookie\.net\/[^"]+)"[^>]*>/gi;
        let am;
        while ((am = allRe.exec(body))) {
            const s = am[1];
            const sl = s.toLowerCase();
            if (sl.includes('wikia-visualization') || sl.includes('wiki-wordmark') || sl.includes('site-logo') || sl.includes('symbol') || sl.includes('favicon') || sl.includes('icon') || sl.includes('sprite')) continue;
            const wRe = /width="(\d+)"/i.exec(am[0]);
            if (wRe && parseInt(wRe[1], 10) < 120) continue;
            imageURL = s;
            break;
        }
    }
    if (imageURL && imageURL.includes('/revision/')) imageURL = imageURL.split('/revision/')[0];

    const text = vsbDecodeEntities(
        body
            .replace(/<style[\s\S]*?<\/style>/gi, ' ')
            .replace(/<script[\s\S]*?<\/script>/gi, ' ')
            .replace(/<sup[^>]*>[\s\S]*?<\/sup>/gi, '')
            .replace(/<(br|\/p|\/div|\/li|\/h[1-6]|\/tr)[^>]*>/gi, '\n')
            .replace(/<[^>]+>/g, ' ')
    ).replace(/[ \t]+/g, ' ');

    let summary = '';
    const pm = body.match(/<p[^>]*>([\s\S]*?)<\/p>/i);
    if (pm) {
        summary = vsbDecodeEntities(pm[1].replace(/<[^>]+>/g, ' ')).replace(/\s+/g, ' ').trim();
        if (summary.length > 400) summary = summary.slice(0, 400) + '...';
    }

    const stats = {};
    const statFields = ["Tier", "Attack Potency", "Speed", "Durability", "Stamina", "Range", "Striking Strength", "Lifting Strength", "Intelligence", "Standard Equipment"];
    for (const field of statFields) {
        const re = new RegExp(field + '\\s*:\\s*([^\\n]+)', 'i');
        const mm = text.match(re);
        if (mm) {
            // VS Battles renders tabber forms side by side ("2-A | 2-A | ...") -
            // the first segment is the base form, which is what players want.
            let val = mm[1].trim().split('|')[0].trim();
            val = val.replace(/\[[^\]]*\]/g, '').replace(/\([^)]*\)/g, '').trim();
            if (val && val !== 'N/A' && val.length < 300) stats[field] = val;
        }
    }

    return { name: pageName, imageUrl: imageURL, summary, stats, pageUrl: pageUrl };
}

// ── Powerscale Fetch ──────────────────────────────────────────────────
api.get('/powerscale/fetch', async (req, res) => {
    const { url } = req.query;
    if (!url) return res.status(400).json({ error: 'URL required' });

    // ── Fast path: MediaWiki API (Cloudflare-exempt, FIX 2026-09-16) ──
    try {
        const __mt = /\/wiki\/(.+)$/.exec(url || '');
        if (__mt) {
            const __title = decodeURIComponent(__mt[1].replace(/_/g, ' '));
            const __api = `https://vsbattles.fandom.com/api.php?action=parse&page=${encodeURIComponent(__title)}&prop=text&format=json&redirects=1&disabletoc=1&disableeditsection=1`;
            const __r = await fetch(__api, {
                headers: {
                    'User-Agent': 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36',
                    'Accept': 'application/json',
                },
                signal: AbortSignal.timeout(20000),
            });
            if (__r.ok) {
                const __j = await __r.json();
                const __html = __j && __j.parse && __j.parse.text && __j.parse.text['*'];
                if (__html && __html.length > 2000) {
                    const __data = vsbExtractFromHtml(__html, (__j.parse && __j.parse.title) || __title, url);
                    if (__data) __data.isDisambiguation = /may refer to|disambiguation page/i.test(__data.summary || '');
                    if (__data && __data.name && (Object.keys(__data.stats).length > 0 || __data.summary)) {
                        console.log(`[PowerscaleFetch] MediaWiki OK: ${__data.name} stats=${Object.keys(__data.stats).length}`);
                        return res.json(__data);
                    }
                }
            }
        }
    } catch (__e) {
        console.error('[PowerscaleFetch] MediaWiki path failed, browser fallback:', __e.message);
    }

    try {
        const b = await getBrowser();
        const page = await setupPage(b);
        await page.goto(url, { waitUntil: 'networkidle2', timeout: 60000 });
        
        await page.evaluate(() => window.scrollTo(0, document.body.scrollHeight / 2));
        await new Promise(r => setTimeout(r, 2000));

        const data = await page.evaluate((pageURL) => {
            // Image
            let imageURL = '';
            const imgEls = Array.from(document.querySelectorAll('img.pi-image-thumbnail'));
            // Fandom wikis sometimes put the series logo as the first image. 
            // Try to find an image that isn't a symbol or logo.
            let bestImg = imgEls.find(img => {
                const src = (img.getAttribute('data-src') || img.src).toLowerCase();
                const alt = (img.getAttribute('alt') || '').toLowerCase();
                return !src.includes('symbol') && !src.includes('logo') && !src.includes('icon') && !alt.includes('symbol') && !alt.includes('logo') && !alt.includes('icon');
            }) || imgEls[0];

            if (bestImg) {
                imageURL = bestImg.getAttribute('data-src') || bestImg.src;
                if (imageURL && imageURL.includes('/revision/')) {
                    imageURL = imageURL.split('/revision/')[0];
                }
            }
            if (!imageURL) {
                const articleImgs = document.querySelectorAll('#mw-content-text img');
                for (const img of articleImgs) {
                    const src = img.src;
                    if (src && src.includes('static.wikia.nocookie.net')) {
                        imageURL = src.split('/revision/')[0];
                        break;
                    }
                }
            }

            // Summary
            let summary = '';
            const firstP = document.querySelector('#mw-content-text p');
            if (firstP) {
                summary = firstP.innerText.trim();
                if (summary.length > 400) summary = summary.substring(0, 400) + '...';
            }

            // Stats
            const stats = {};
            const statFields = ["Tier", "Attack Potency", "Speed", "Durability", "Stamina", "Range", "Striking Strength", "Lifting Strength", "Intelligence", "Standard Equipment"];
            const contentNode = document.querySelector('#mw-content-text');
            const pageText = contentNode ? contentNode.innerText : document.body.innerText;
            
            for (const field of statFields) {
                const re = new RegExp(`${field}\\s*:\\s*(.+)`, 'i');
                const match = pageText.match(re);
                if (match) {
                    let val = match[1].split('\n')[0].trim();
                    val = val.replace(/\[[^\]]+\]/g, '').replace(/\([^)]+\)/g, '').split('|').pop().trim();
                    if (val && val !== 'N/A' && val.length < 300) {
                        stats[field] = val;
                    }
                }
            }

            // Name
            const h1 = document.querySelector('h1.page-header__title') || document.querySelector('#firstHeading');
            const name = h1 ? h1.innerText.trim() : '';

            return { name, imageUrl: imageURL, summary, stats, pageUrl: pageURL };
        }, url);

        await page.close();
        if (data) data.isDisambiguation = /may refer to|disambiguation page/i.test(data.summary || '');
        res.json(data);
    } catch (err) {
        console.error('[PowerscaleFetch] Error:', err.message);
        res.status(500).json({ error: err.message });
    }
});

// ── Anikai Scraper ──────────────────────────────────────────────────
api.get('/anikai', async (req, res) => {
    const { title } = req.query;
    if (!title) return res.status(400).json({ error: 'Title required' });

    try {
        const b = await getBrowser();
        const page = await setupPage(b);
        const searchURL = `https://anikai.to/browser?keyword=${encodeURIComponent(title)}`;
        
        await page.goto(searchURL, { waitUntil: 'networkidle2', timeout: 60000 });

        const watchLink = await page.evaluate((fallback) => {
            const link = document.querySelector('a[href*="/watch/"]');
            if (!link) return fallback;
            let href = link.getAttribute('href');
            if (href.startsWith('/')) href = 'https://anikai.to' + href;
            return href + '#ep=1';
        }, searchURL);

        await page.close();
        res.json({ watchLink });
    } catch (err) {
        console.error('[Anikai] Error:', err.message);
        res.status(500).json({ error: err.message });
    }
});

// ── Anime News Scraper ──────────────────────────────────────────────────
api.get('/news', async (req, res) => {
    try {
        const b = await getBrowser();
        const page = await setupPage(b);
        const newsURL = 'https://animecorner.me/category/anime-news/';
        
        await page.goto(newsURL, { waitUntil: 'networkidle2', timeout: 60000 });

        const articles = await page.evaluate(() => {
            const cards = document.querySelectorAll('article');
            const results = [];
            const limit = 5;

            for (let i = 0; i < Math.min(cards.length, limit); i++) {
                const card = cards[i];
                const titleEl = card.querySelector('h2, h3');
                const linkEl = card.querySelector('a');
                const imgEl = card.querySelector('img');

                if (titleEl && linkEl) {
                    results.push({
                        title: titleEl.innerText.trim(),
                        link: linkEl.href,
                        img: imgEl ? (imgEl.getAttribute('data-src') || imgEl.src) : ''
                    });
                }
            }
            return results;
        });

        await page.close();
        res.json({ articles });
    } catch (err) {
        console.error('[AnimeNews] Error:', err.message);
        res.status(500).json({ error: err.message });
    }
});

app.listen(port, () => {
    console.log(`🚀 Puppeteer Scraper API listening on port ${port}`);
});