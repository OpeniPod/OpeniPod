#!/usr/bin/env node
// Optional real-browser regression: no npm dependencies, no existing browser
// sessions or open ports touched. Run:
//   node --experimental-websocket scripts/test-theme-editor-browser.mjs
// Requires Node 20+, Go, and /usr/bin/chromium. Starts isolated loopback
// editor and headless Chromium on dynamically allocated ports; cleans up both.
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { existsSync } from 'node:fs';
import { mkdir, mkdtemp, readFile, rm, writeFile } from 'node:fs/promises';
import net from 'node:net';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const pause = ms => new Promise(resolve => setTimeout(resolve, ms));
const childProcesses = [];
let socket;
let chromeProfile;

async function freePort() {
  const server = net.createServer();
  await new Promise((resolve, reject) => {
    server.once('error', reject);
    server.listen(0, '127.0.0.1', resolve);
  });
  const port = server.address().port;
  await new Promise((resolve, reject) => server.close(err => err ? reject(err) : resolve()));
  return port;
}

function launch(binary, args, label) {
  const child = spawn(binary, args, {
    cwd: repoRoot,
    env: { ...process.env, GOTOOLCHAIN: process.env.GOTOOLCHAIN || 'local' },
    stdio: ['ignore', 'pipe', 'pipe'],
    detached: true,
  });
  let recentOutput = '';
  let spawnError;
  child.on('error', error => { spawnError = error; recentOutput += error.message; });
  for (const stream of [child.stdout, child.stderr]) {
    stream.on('data', data => {
      recentOutput = (recentOutput + String(data)).slice(-3000);
    });
  }
  childProcesses.push(child);
  return {
    child,
    label,
    output: () => recentOutput,
    error: () => spawnError?.message || (child.exitCode !== null ? `${label} exited ${child.exitCode}: ${recentOutput}` : ''),
  };
}

async function ready(description, probe, maximumMs = 18000) {
  const deadline = Date.now() + maximumMs;
  let lastError;
  while (Date.now() < deadline) {
    try {
      const value = await probe();
      if (value) return value;
    } catch (error) {
      lastError = error;
    }
    await pause(125);
  }
  throw new Error(`${description} was not ready${lastError ? `: ${lastError.message}` : ''}`);
}

function terminate(child) {
  if (!child?.pid) return;
  try { process.kill(-child.pid, 'SIGTERM'); } catch (error) {
    if (error.code !== 'ESRCH') throw error;
  }
}

const errors = [];
const badResponses = [];
let seq = 0;
const pending = new Map();

function handleCDP(event) {
  const message = JSON.parse(String(event.data));
  if (typeof message.id === 'number') {
    const request = pending.get(message.id);
    if (!request) return;
    pending.delete(message.id);
    clearTimeout(request.timer);
    if (message.error) request.reject(new Error(`${request.method}: ${message.error.message}`));
    else request.resolve(message.result ?? {});
    return;
  }
  if (message.method === 'Runtime.exceptionThrown') {
    const exception = message.params.exceptionDetails;
    errors.push(`JavaScript exception: ${exception.exception?.description ?? exception.text}`);
  }
  if (message.method === 'Runtime.consoleAPICalled' && ['error', 'assert'].includes(message.params.type)) {
    errors.push(`console.${message.params.type}: ${message.params.args.map(a => a.value ?? a.description).join(' ')}`);
  }
  if (message.method === 'Log.entryAdded' && message.params.entry.level === 'error') {
    errors.push(`browser log: ${message.params.entry.text}`);
  }
  if (message.method === 'Network.responseReceived' && message.params.response.status >= 400) {
    badResponses.push(`${message.params.response.status} ${message.params.response.url}`);
  }
  if (message.method === 'Network.loadingFailed' && !message.params.canceled &&
      message.params.errorText !== 'net::ERR_ABORTED') {
    errors.push(`network failure: ${message.params.errorText}`);
  }
}

function cdp(method, params = {}) {
  const id = ++seq;
  return new Promise((resolve, reject) => {
    const timer = setTimeout(() => {
      pending.delete(id);
      reject(new Error(`CDP timeout: ${method}`));
    }, 10000);
    pending.set(id, { resolve, reject, timer, method });
    socket.send(JSON.stringify({ id, method, params }));
  });
}

async function evaluate(expression) {
  const result = await cdp('Runtime.evaluate', {
    expression, returnByValue: true, awaitPromise: true,
  });
  if (result.exceptionDetails) {
    throw new Error(`browser evaluation: ${result.exceptionDetails.exception?.description ?? result.exceptionDetails.text}`);
  }
  return result.result.value;
}

async function waitFor(message, expression) {
  return ready(message, async () => evaluate(expression), 10000);
}

function capture() {
  return `(() => {
    const summary = id => {
      const img = document.getElementById(id);
      return { src: img?.src || '', ready: !!img?.complete && img.naturalWidth===240,
        width: img?.naturalWidth, height: img?.naturalHeight };
    };
    return { tracks: summary('tracks-img'), playing: summary('playing-img') };
  })()`;
}

async function images() {
  return evaluate(capture());
}

async function waitImages(before, screens = ['tracks', 'playing'], height = 320) {
  return waitFor('updated PNG previews', `(() => {
    const before = ${JSON.stringify(before)};
    const screens = ${JSON.stringify(screens)};
    return screens.every(screen => {
      const img = document.getElementById(screen + '-img');
      return img.complete && img.naturalWidth===240 && img.naturalHeight===${height} && img.src!==before[screen].src;
    });
  })()`);
}

async function setControl(selector, value, eventName = 'input') {
  const applied = await evaluate(`(() => {
    const node = document.querySelector(${JSON.stringify(selector)});
    if (!node) return false;
    node.value=${JSON.stringify(String(value))};
    node.dispatchEvent(new Event(${JSON.stringify(eventName)}, { bubbles:true }));
    return node.value===${JSON.stringify(String(value))};
  })()`);
  assert.ok(applied, `could not set ${selector}=${value}`);
}

// Sample real Go-rendered preview pixels through Chromium's canvas.
async function pixel(screen, x, y) {
  return evaluate(`(() => {
    const img = document.getElementById(${JSON.stringify(screen+'-img')});
    const canvas = document.createElement('canvas');
    canvas.width=img.naturalWidth;canvas.height=img.naturalHeight;
    const c=canvas.getContext('2d',{willReadFrequently:true});c.drawImage(img,0,0);
    return Array.from(c.getImageData(${x},${y},1,1).data).slice(0,3);
  })()`);
}

// Locate a distinctive color in the rendered image, independent of layout.
async function colorRegion(screen, rgb) {
  return evaluate(`(() => {
    const img = document.getElementById(${JSON.stringify(screen+'-img')});
    const canvas=document.createElement('canvas');canvas.width=img.naturalWidth;canvas.height=img.naturalHeight;
    const context=canvas.getContext('2d',{willReadFrequently:true});context.drawImage(img,0,0);
    const d=context.getImageData(0,0,canvas.width,canvas.height).data;
    let count=0,xsum=0,ysum=0;
    for (let y=0;y<canvas.height;y++) for(let x=0;x<canvas.width;x++) {
      const i=(y*canvas.width+x)*4;
      if(d[i]===${rgb[0]} && d[i+1]===${rgb[1]} && d[i+2]===${rgb[2]}) {xsum+=x;ysum+=y;count++;}
    }
    return count>25 ? {center:xsum/count,y:ysum/count,count}:null;
  })()`);
}

async function vinylCenter(rgb) {
  return colorRegion('playing', rgb);
}

async function firstTrackHeight() {
  return evaluate(`(() => {
    const img=document.getElementById('tracks-img');
    const c=document.createElement('canvas');c.width=img.naturalWidth;c.height=img.naturalHeight;
    const ctx=c.getContext('2d',{willReadFrequently:true});ctx.drawImage(img,0,0);
    const col=ctx.getImageData(20,0,1,160).data;
    let run=0,longest=0;
    for(let i=0;i<col.length;i+=4) {
      if(col[i]===32 && col[i+1]===32 && col[i+2]===57) {run++;longest=Math.max(longest,run);}
      else run=0;
    }
    return longest;
  })()`);
}

async function checkContrast() {
  const values = await evaluate(`(() => {
    const pairs = [
      ['header h1','header'], ['.muted','header'],
      ['#identity .field','#identity'], ['#identity input','#identity input'],
      ['#editor-theme','#editor-theme'], ['#download','#download'],
      ['#feedback','.preview-area section'], ['figcaption','.preview-area section']
    ];
    const rgb = s => s.match(/[0-9]+(?:[.][0-9]+)?/g).slice(0,3).map(Number);
    const l = c => rgb(c).map(x=>x/255).map(x=>x<=.04045?x/12.92:((x+.055)/1.055)**2.4)
      .reduce((a,v,i)=>a+v*[.2126,.7152,.0722][i],0);
    const background = node => {
      for(let e=node;e;e=e.parentElement) {
        const color=getComputedStyle(e).backgroundColor;
        if(color!=='rgba(0, 0, 0, 0)' && color!=='transparent') return color;
      }
      return 'rgb(255,255,255)';
    };
    return pairs.map(([a,b])=>{
      const text=l(getComputedStyle(document.querySelector(a)).color), bg=l(background(document.querySelector(b)));
      return {field:a, ratio:(Math.max(text,bg)+.05)/(Math.min(text,bg)+.05)};
    });
  })()`);
  for (const {field,ratio} of values) assert.ok(ratio>=4.5,`low contrast for ${field}: ${ratio}`);
}

async function checkResponsive() {
  for (const [width,height] of [[1440,900],[1280,720],[1024,768],[768,1024],[375,812]]) {
    await cdp('Emulation.setDeviceMetricsOverride',{width,height,deviceScaleFactor:1,mobile:false});
    const fits = await evaluate(`(() => {
      const doc=document.documentElement;
      return doc.scrollWidth<=doc.clientWidth+1 &&
        ['tracks-img','playing-img'].every(id=>{
          const r=document.getElementById(id).getBoundingClientRect();
          return r.width>0 && r.left>=0 && r.right<=doc.clientWidth+1;
        });
    })()`);
    assert.ok(fits, `horizontal overflow at ${width}x${height}`);
  }
  await cdp('Emulation.setDeviceMetricsOverride',{width:1440,height:900,deviceScaleFactor:1,mobile:false});
}

// A small hash of artwork region pixels excludes changing progress/clock text
// and demonstrates that the record itself visibly rotates during playback.
async function vinylHash() {
  return evaluate(`(() => {
    const img=document.getElementById('playing-img');
    const canvas=document.createElement('canvas');canvas.width=img.naturalWidth;canvas.height=img.naturalHeight;
    const c=canvas.getContext('2d',{willReadFrequently:true});c.drawImage(img,0,0);
    const data=c.getImageData(0,45,240,135).data;
    let hash=2166136261;
    for(let i=0;i<data.length;i++){hash=Math.imul(hash^data[i],16777619)>>>0;}
    return hash;
  })()`);
}

async function main() {
  assert.equal(typeof WebSocket, 'function',
    'Node 20 requires --experimental-websocket: node --experimental-websocket scripts/test-theme-editor-browser.mjs');
  const httpPort = await freePort();
  const goBinary = process.env.GO_BINARY || (existsSync('/usr/local/go/bin/go') ? '/usr/local/go/bin/go' : 'go');
  const server = launch(goBinary,
    ['run', './cmd/theme-editor', '-port', String(httpPort)], 'theme editor');
  const editor = `http://127.0.0.1:${httpPort}`;
  await ready('theme editor HTTP', async () => {
    if (server.error()) throw new Error(server.error());
    const response = await fetch(editor + '/default');
    return response.ok;
  });

  chromeProfile = await mkdtemp(path.join(os.tmpdir(), 'openipod-editor-browser-'));
  const browser = launch(process.env.CHROMIUM || '/usr/bin/chromium', [
    '--headless=new', '--no-first-run', '--no-default-browser-check', '--disable-extensions',
    '--disable-sync', '--disable-background-networking', '--disable-dev-shm-usage',
    '--window-size=1440,900',
    `--user-data-dir=${chromeProfile}`,
    '--remote-debugging-address=127.0.0.1', '--remote-debugging-port=0',
    'about:blank',
  ], 'private Chromium');
  // Chromium chooses its own free CDP port and records it in this private
  // profile. No fixed debug port or interaction with an existing browser.
  const debugPort = await ready('Chromium DevToolsActivePort', async () => {
    if (browser.error()) throw new Error(browser.error());
    const contents = await readFile(path.join(chromeProfile, 'DevToolsActivePort'), 'utf8');
    const port = Number(contents.split('\n', 1)[0]);
    return Number.isInteger(port) && port > 0 && port < 65536 ? port : false;
  });
  const targets = await ready('Chromium CDP', async () => {
    if (browser.error()) throw new Error(browser.error());
    const response = await fetch(`http://127.0.0.1:${debugPort}/json/list`);
    if (!response.ok) return null;
    const list = await response.json();
    return list.find(item => item.type === 'page' && item.url === 'about:blank');
  });
  socket = new WebSocket(targets.webSocketDebuggerUrl);
  await new Promise((resolve, reject) => {
    socket.addEventListener('open', resolve, { once: true });
    socket.addEventListener('error', reject, { once: true });
  });
  socket.addEventListener('message', handleCDP);
  for (const command of ['Page.enable', 'Runtime.enable', 'Log.enable', 'Network.enable']) {
    await cdp(command);
  }
  await cdp('Emulation.setDeviceMetricsOverride', {
    width: 1440, height: 900, deviceScaleFactor: 1, mobile: false,
  });
  await cdp('Page.navigate', { url: editor + '/' });
  await waitFor('both initial previews', `(() => {
    return ['tracks-img','playing-img'].every(id => {
      const img=document.getElementById(id);
      return img && img.complete && img.naturalWidth===240 && img.naturalHeight===480;
    });
  })()`);
  console.log('PASS: both native-renderer PNG previews loaded in isolated Chromium');

  if (process.argv.includes('--cassette')) {
    await setControl('#status', 'paused', 'change');
    await pause(500);
    const colors = await evaluate('JSON.stringify(theme.colors)');
    const before = await images();
    await setControl('#artwork select', 'cassette');
    await waitImages(before, ['playing'], 480);
    assert.equal(await evaluate('JSON.stringify(theme.colors)'), colors,
      'cassette selection changed the classic palette');
    await pause(400);
    const pausedHash = await vinylHash();
    await pause(500);
    assert.equal(await vinylHash(), pausedHash, 'paused cassette moved');
    await setControl('#status', 'playing', 'change');
    await ready('cassette reel animation', async () => {
      const current = await vinylHash();
      return current !== pausedHash ? current : false;
    }, 5000);
    await evaluate("document.getElementById('reset').click()");
    await waitFor('original vinyl restored', "document.querySelector('#artwork select').value === 'vinyl'");
    assert.equal(await evaluate('JSON.stringify(theme.colors)'), colors);
    assert.deepEqual(errors, [], `browser errors: ${errors.join('; ')}`);
    assert.deepEqual(badResponses, []);
    console.log('PASS: detailed cassette renders, rotates, freezes on pause and preserves the classic palette');
    console.log('PASS: original vinyl restored; isolated browser and editor will be stopped');
    return;
  }

  // Editor appearance is independent from the exported player theme.
  const originalTheme = await evaluate('JSON.stringify(theme)');
  const appearance = async () => evaluate('({mode:document.documentElement.dataset.editorTheme, background:getComputedStyle(document.documentElement).backgroundColor})');
  assert.deepEqual(await appearance(), {mode:'light',background:'rgb(245, 246, 248)'});
  const previewBackground = await pixel('playing', 0, 0);
  assert.deepEqual(previewBackground, [18,17,43], 'native preview must not draw a status strip');
  const screenshotDir = process.env.OPENIPOD_BROWSER_SCREENSHOTS;
  async function screenshot(name) {
    if (!screenshotDir) return;
    await mkdir(screenshotDir, {recursive:true});
    const result = await cdp('Page.captureScreenshot', {format:'png'});
    await writeFile(path.join(screenshotDir, name), Buffer.from(result.data,'base64'));
  }
  await checkContrast();
  await checkResponsive();
  await screenshot('editor-light.png');
  await evaluate("document.getElementById('editor-theme').click()");
  assert.deepEqual(await appearance(), {mode:'dark',background:'rgb(10, 18, 32)'});
  assert.equal(await evaluate('JSON.stringify(theme)'), originalTheme);
  assert.deepEqual(await pixel('playing', 0, 0), previewBackground);
  await checkContrast();
  await checkResponsive();
  await screenshot('editor-dark.png');
  await cdp('Page.reload', {});
  await waitFor('dark appearance restored after reload', `document.documentElement.dataset.editorTheme==='dark' && document.getElementById('playing-img')?.naturalHeight===480`);
  await evaluate("document.getElementById('editor-theme').click()");
  assert.equal((await appearance()).mode, 'light');
  assert.equal(await evaluate('JSON.stringify(theme)'), originalTheme);
  assert.equal(await evaluate("document.querySelectorAll('#order .order-row').length"), 5);
  assert.equal(await evaluate("document.querySelector('#artwork').textContent.includes('Seek buttons')"), false);
  console.log('PASS: light/dark switch persists, text contrast >=4.5:1, responsive at 375–1440px, player palette independent, no extra panel');
  const beforeHeight = await images();
  await setControl('#height', 320, 'change');
  await waitImages(beforeHeight);


  // Geometry changes in the real renderer, including on the shorter screen.
  const before = await images();
  assert.equal(await firstTrackHeight(), 33, 'default row height');
  await setControl('[data-path="track_row_height"]', 42);
  await waitImages(before);
  assert.equal(await firstTrackHeight(), 42, 'edited row height');
  console.log('PASS: track row height moves a pixel-verified row boundary');

  // Cover/none and block order must change actual rendered pixels.
  await setControl('#status','paused','change');
  await setControl('#height',480,'change');
  await waitFor('tall paused preview',`document.getElementById('playing-img').naturalHeight===480`);
  const cover = await ready('sample album cover pixels',()=>colorRegion('playing',[195,94,75]));
  assert.ok(cover.count>1000,'expected a large sample cover');
  const coverImages=await images();
  await setControl('[data-path="now_playing.artwork"]','none');
  await waitImages(coverImages,['playing'],480);
  assert.equal(await colorRegion('playing',[195,94,75]),null,'none must hide cover');
  const noneImages=await images();
  await setControl('[data-path="now_playing.artwork"]','cover');
  await waitImages(noneImages,['playing'],480);
  const oldCover=await colorRegion('playing',[195,94,75]);
  const orderedImages=await images();
  await evaluate("document.querySelector('[aria-label=\"Move down: artwork\"]').click()");
  await waitImages(orderedImages,['playing'],480);
  const movedCover=await colorRegion('playing',[195,94,75]);
  assert.ok(movedCover.y>oldCover.y+20,'reordering artwork must move actual cover down');
  const oldColors=await images();
  await setControl('[data-path="colors.background"]','#112233');
  await waitImages(oldColors,['tracks','playing'],480);
  assert.deepEqual(await pixel('tracks',0,0),[17,34,51]);
  assert.deepEqual(await pixel('playing',0,0),[17,34,51]);
  console.log('PASS: cover/none visibility, real reordered artwork and both preview background colors');

  // Exercise an actual Chromium download and file-input import round trip.
  const downloadDir=path.join(chromeProfile,'downloads');
  await mkdir(downloadDir,{recursive:true});
  await cdp('Page.setDownloadBehavior',{behavior:'allow',downloadPath:downloadDir});
  await setControl('[data-path="name"]','Browser Roundtrip','change');
  const savedTheme=JSON.parse(await evaluate('JSON.stringify(theme)'));
  await evaluate("document.getElementById('download').click()");
  const downloadPath=path.join(downloadDir,'browser-roundtrip.json');
  const exported=await ready('downloaded JSON file',async()=>JSON.parse(await readFile(downloadPath,'utf8')));
  assert.deepEqual(exported,savedTheme);
  await evaluate("document.getElementById('reset').click()");
  await waitFor('reset before import',`theme.name==='Vinyl'`);
  const {root}=await cdp('DOM.getDocument');
  const {nodeId}=await cdp('DOM.querySelector',{nodeId:root.nodeId,selector:'#file'});
  await cdp('DOM.setFileInputFiles',{nodeId,files:[downloadPath]});
  await waitFor('imported custom theme',`theme.name==='Browser Roundtrip' && document.querySelector('[data-path="name"]').value==='Browser Roundtrip'`);
  assert.deepEqual(JSON.parse(await evaluate('JSON.stringify(theme)')),exported);
  await ready('imported Go preview colors',async()=>JSON.stringify(await pixel('playing',0,0))==='[17,34,51]');
  console.log('PASS: actual downloaded JSON reopens via file input with order, geometry and colors intact');
  if (screenshotDir) await writeFile(path.join(screenshotDir,'browser-roundtrip.json'),JSON.stringify(exported,null,2)+'\n');

  await evaluate("document.getElementById('reset').click()");
  await waitFor('reset before vinyl',`theme.name==='Vinyl'`);
  const beforeShort=await images();
  await setControl('#height',320,'change');
  await waitImages(beforeShort);
  await setControl('#status','playing','change');
  await setControl('#artwork select', 'vinyl');
  await setControl('#artwork .field:nth-child(3) input', 64);
  await setControl('#vinyl input[type=color]', '#fa04b0');
  await setControl('#artwork .field:nth-child(2) select', 'left');
  await waitFor('vinyl at left', `(() => {
    const img=document.getElementById('playing-img');
    return img?.complete && img.naturalWidth===240 && document.querySelector('#artwork select')?.value==='vinyl';
  })()`);
  // Wait for the debounced Go preview to finish, not only the DOM change.
  await pause(450);
  const left = await vinylCenter([250,4,176]);
  assert.ok(left?.count > 25, 'left-aligned vinyl color not found in rendered image');
  await setControl('#artwork .field:nth-child(2) select', 'right');
  // The animation timer also publishes PNGs while playing: a changed URL
  // alone is insufficient proof that the debounced alignment reached Go.
  const right = await ready('right-aligned vinyl disc pixels', async () => {
    const item = await vinylCenter([250,4,176]);
    return item?.count > 25 && item.center - left.center > 80 ? item : false;
  }, 6000);
  assert.ok(right?.count > 25 && right.center - left.center > 80,
    `vinyl artwork alignment did not move disc right: left=${JSON.stringify(left)} right=${JSON.stringify(right)}`);
  console.log(`PASS: artwork alignment moved real vinyl disc center x=${left.center.toFixed(1)} -> ${right.center.toFixed(1)}`);

  // The animation timer must change vinyl pixels, not merely a seek label.
  await setControl('#position', 32);
  await pause(450);
  const firstHash = await vinylHash();
  const firstPosition = await evaluate('positionMs');
  const moved = await ready('playing vinyl rotation', async () => {
    const hash = await vinylHash();
    return hash !== firstHash ? hash : false;
  }, 5000);
  const secondPosition = await evaluate('positionMs');
  assert.ok(moved !== firstHash && secondPosition > firstPosition,
    'vinyl PNG did not rotate while its timer advanced');
  console.log('PASS: playing vinyl artwork actually animates as position advances');

  await setControl('#status', 'paused', 'change');
  await setControl('#position', 73);
  await waitFor('paused at 01:13', `(() => document.getElementById('time-label').textContent === '01:13')()`);
  await pause(400);
  const stationaryHash = await vinylHash();
  await pause(600);
  assert.equal(await vinylHash(), stationaryHash, 'paused vinyl rendered different pixels without input');
  await setControl('#track', '2', 'change');
  await waitFor('paused track switch resetting position', `(() => {
    return document.getElementById('track').value==='2' &&
      document.getElementById('time-label').textContent==='00:00' &&
      document.getElementById('position').value==='0';
  })()`);
  await pause(500);
  assert.equal(await evaluate('document.getElementById("time-label").textContent'), '00:00');
  console.log('PASS: paused track switch resets position to 00:00; playback stays paused');

  const clicked = await evaluate(`(() => {document.getElementById('reset').click();return true;})()`);
  assert.ok(clicked);
  await waitFor('default reset in editor', `(() => {
    return document.querySelector('#identity input')?.value==='Vinyl' &&
      document.querySelector('#artwork select')?.value==='cover' &&
      document.querySelectorAll('#layout input[type=number]')[4]?.value==='33' &&
      document.querySelector('#colors input[type=color]')?.value==='#12112b';
  })()`);
  await ready('Go-rendered default background after reset', async () => {
    const sampled = await pixel('tracks', 0, 200);
    return sampled.join(',') === '18,17,43' ? sampled : false;
  });
  // The selected demo track may have changed, so compare the documented
  // default dimensions rather than stale selected-row pixels from track #1.
  console.log('PASS: reset restores builtin controls and real PNG background');

  // Capture HTTP errors including favicon and browser-side JavaScript errors.
  await pause(350);
  assert.deepEqual(badResponses, [], `browser received HTTP >= 400: ${badResponses.join('; ')}`);
  assert.deepEqual(errors, [], `browser console/runtime errors: ${errors.join('; ')}`);
  console.log('PASS: no favicon 404, browser console error, or JavaScript exception');
  console.log('PASS: browser regression complete; all child processes will be stopped');
}

try {
  await main();
} catch (error) {
  console.error('FAIL:', error.stack ?? error);
  process.exitCode = 1;
} finally {
  if (socket) socket.close();
  for (const child of childProcesses.reverse()) terminate(child);
  await pause(250);
  if (chromeProfile) await rm(chromeProfile, { recursive: true, force: true });
}
