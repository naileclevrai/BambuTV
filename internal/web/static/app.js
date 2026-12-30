import {VideoRTC} from './video-rtc.js';

const $ = id => document.getElementById(id);
const root = document.documentElement;
const flag = (name, on) => root.classList.toggle(name, !!on);
const text = (id, value) => {
    const el = $(id);
    if (el.textContent !== value) el.textContent = value;
};
const make = (tag, cls, value) => {
    const el = document.createElement(tag);
    if (cls) el.className = cls;
    if (value !== undefined) el.textContent = value;
    return el;
};

let view = null;
let lastEvent = 0;
let lastOpen = 0;

/* ── Vidéo ─────────────────────────────────────────────────────────── */

class Player extends VideoRTC {
    constructor() {
        super();
        this.mode = 'webrtc,mse,hls';
        this.media = 'video';
        this.pcConfig = {bundlePolicy: 'max-bundle', iceServers: []}; // réseau local uniquement
        this.RECONNECT_TIMEOUT = 4000;
        this.lastTime = 0;
        this.lastMove = 0;
        this.error = '';
    }

    oninit() {
        super.oninit();
        this.video.controls = false;
        this.video.muted = true; // requis pour la lecture automatique
        this.video.autoplay = true;
        this.video.disablePictureInPicture = true;
    }

    onconnect() {
        const started = super.onconnect();
        if (started) this.lastMove = Date.now();
        return started;
    }

    onopen() {
        const modes = super.onopen();
        this.onmessage.errors = msg => {
            if (msg.type === 'error') this.error = msg.value;
        };
        return modes;
    }

    // Appelé chaque seconde : détecte une image figée et relance la connexion.
    check() {
        if (!this.video || document.hidden) return;
        const now = Date.now();
        const t = this.video.currentTime;
        if (t !== this.lastTime && this.video.readyState >= 2) {
            this.lastTime = t;
            this.lastMove = now;
            this.error = '';
            this.playing = true;
        } else if (now - this.lastMove > 4000) {
            this.playing = false;
        }
        // La P2S peut mettre plusieurs secondes à envoyer sa première image clé.
        if (now - this.lastMove > 12000) {
            this.lastMove = now;
            if (this.reconnectTID) {
                clearTimeout(this.reconnectTID);
                this.reconnectTID = 0;
            }
            this.ondisconnect();
            this.onconnect();
        }
    }
}

customElements.define('video-rtc', Player);
const player = $('player');
player.src = '/api/video/ws';

function renderCamera() {
    flag('playing', player.playing);
    if (player.playing) return;
    let title = 'Connexion à la caméra…', help = '';
    if (view && view.link === 'offline') {
        title = 'Imprimante hors ligne';
        help = 'La caméra revient automatiquement dès que la P2S répond.';
    } else if (view && view.link === 'online' && view.camera === 'disabled') {
        title = 'Caméra locale désactivée';
        help = 'Sur l\'écran de la P2S, active « LAN Only Liveview » dans les réglages LAN. Le mode LAN Only peut rester désactivé.';
    } else if (/401|unauthorized|user\/pass/i.test(player.error)) {
        title = 'Accès à la caméra refusé';
        help = 'Vérifie PRINTER_ACCESS_CODE dans le fichier .env.';
    } else if (player.error) {
        title = 'Caméra indisponible';
        help = 'Nouvelle tentative en cours…';
    }
    text('camera-title', title);
    text('camera-help', help);
}

/* ── Télémétrie ────────────────────────────────────────────────────── */

const duration = min => min >= 60 ? Math.floor(min / 60) + ' h ' + String(min % 60).padStart(2, '0') : min + ' min';

function clock(ms) {
    const d = new Date(ms), now = new Date();
    const time = d.toLocaleTimeString('fr-FR', {hour: '2-digit', minute: '2-digit'});
    if (d.toDateString() === now.toDateString()) return time;
    return d.toLocaleDateString('fr-FR', {weekday: 'short'}) + ' ' + time;
}

function renderTemp(id, t) {
    text('t-' + id, t ? Math.round(t.current) + '°' : '–');
    text('g-' + id, t && t.target > 0 ? 'cible ' + Math.round(t.target) + '°' : '');
    $('t-' + id).parentNode.classList.toggle('heating', !!t && t.target > 0);
}

// Ne reconstruit une zone que si ses données changent : léger pour les TV.
const cache = {};
function section(id, data, build) {
    const key = JSON.stringify(data);
    if (cache[id] === key) return;
    cache[id] = key;
    const el = $(id);
    el.textContent = '';
    build(el);
}

function chip(slot) {
    const el = make('span', 'chip');
    const c = slot.empty ? [] : slot.colors || [];
    if (c.length === 1) el.style.background = c[0];
    else if (c.length > 1) {
        const step = 100 / c.length;
        el.style.background = 'linear-gradient(90deg,' + c.map((x, i) => `${x} ${i * step}%,${x} ${(i + 1) * step}%`).join() + ')';
    }
    return el;
}

function renderAMS(el, units, external) {
    el.classList.toggle('compact', units.length > 1);
    if (!units.length) el.appendChild(make('div', 'dry', 'Aucun AMS détecté'));
    for (const u of units) {
        const box = make('div', 'unit');
        const head = make('header');
        head.appendChild(make('h2', '', units.length > 1 ? 'AMS ' + String.fromCharCode(65 + (u.id & 127)) : 'AMS'));
        const env = [];
        if (u.temp !== null) env.push(Math.round(u.temp) + ' °C');
        if (u.humidity !== null) env.push(u.humidity + ' % HR');
        head.appendChild(make('span', '', env.join('  ·  ')));
        box.appendChild(head);
        if (u.drying) {
            const parts = [u.dryLabel];
            if (u.dryTemp > 0) parts.push(u.dryTemp + ' °C');
            if (u.dryMinutes > 0) parts.push('reste ' + duration(u.dryMinutes));
            box.appendChild(make('div', 'dry', parts.join('  ·  ')));
        }
        const slots = make('div', 'slots');
        for (const s of u.slots || []) {
            const row = make('div', 'slot' + (s.active ? ' active' : '') + (s.empty ? ' empty' : ''));
            row.appendChild(chip(s));
            const name = make('div', 'name');
            name.appendChild(make('b', '', s.empty ? 'Vide' : s.name || s.type || 'Non défini'));
            const sub = ['Emplacement ' + s.number];
            if (s.active) sub.push('utilisé');
            name.appendChild(make('small', '', sub.join(', ')));
            row.appendChild(name);
            if (!s.empty && s.remain !== null) row.appendChild(make('small', '', s.remain + ' %'));
            slots.appendChild(row);
        }
        box.appendChild(slots);
        el.appendChild(box);
    }
    if (external) el.appendChild(make('div', 'dry', 'Bobine externe utilisée'));
}

function renderAlerts(alerts) {
    const el = $('alerts');
    el.hidden = !alerts.length;
    el.tabIndex = alerts.length ? 0 : -1;
    if (!alerts.length) {
        if (!$('dialog').hidden) closeDialog();
        if (document.activeElement === el) $('camera').focus();
    }
    section('alerts', alerts, box => {
        if (!alerts.length) return;
        box.className = 'focusable ' + alerts[0].severity;
        box.appendChild(make('b', '', alerts.length > 1 ? alerts.length + ' alertes' : 'Alerte'));
        box.appendChild(make('p', '', alerts[0].text));
    });
    section('dialog-list', alerts, box => alerts.slice(0, 5).forEach(a => {
        const item = make('article', a.severity);
        item.appendChild(make('p', '', a.text));
        item.appendChild(make('small', '', 'Code ' + a.code));
        box.appendChild(item);
    }));
}

function render() {
    const v = view;
    const fresh = Date.now() - lastEvent < 25000;
    flag('stale', !v || v.link !== 'online' || !fresh);
    renderCamera();
    if (!v) {
        text('state', 'Connexion…');
        return;
    }
    const running = ['RUNNING', 'PAUSE', 'PREPARE', 'SLICING'].includes(v.state);
    flag('ready', v.ready && running);
    flag('paused', v.state === 'PAUSE');
    flag('error', v.state === 'FAILED');
    text('file', v.file || (v.ready ? 'Aucune impression' : 'Bambu Lab P2S'));
    text('state', !fresh ? 'Serveur injoignable, reconnexion…' : v.link !== 'online' ? v.linkText : v.stage || v.stateLabel);

    const pct = v.ready ? v.percent : 0;
    if (cache.pct !== pct) {
        cache.pct = pct;
        $('pct').textContent = pct;
        $('pct').appendChild(make('small', '', '%'));
        $('fill').style.transform = `translateX(${pct - 100}%)`;
    }
    const eta = v.eta ? clock(v.eta) : '–';
    text('remaining', running && v.remaining > 0 ? duration(v.remaining) : '–');
    text('eta', eta);
    text('layer', v.layers ? v.layer + ' / ' + v.layers : '–');
    text('speed', v.speed ? v.speed + (v.speedPercent ? ' ' + v.speedPercent + ' %' : '') : '–');
    text('mini-pct', pct + ' %');
    text('mini-text', v.eta ? duration(v.remaining) + ', fin à ' + eta : v.stateLabel);

    renderTemp('nozzle', v.nozzle);
    renderTemp('bed', v.bed);
    renderTemp('chamber', v.chamber);
    section('fans', v.fans, el => v.fans.forEach(f => {
        const row = make('div', 'fan');
        row.appendChild(make('span', '', f.name));
        const bar = make('div'), fill = make('i');
        fill.style.width = f.percent + '%';
        bar.appendChild(fill);
        row.appendChild(bar);
        row.appendChild(make('b', '', f.percent ? f.percent + ' %' : 'Arrêt'));
        el.appendChild(row);
    }));
    $('fans').hidden = $('ams').hidden = !v.ready;
    section('ams', [v.ams, v.external], el => renderAMS(el, v.ams, v.external));
    renderAlerts(v.alerts);
}

let source = null;
function listen() {
    if (source) source.close();
    source = new EventSource('/api/events');
    lastOpen = Date.now();
    source.onmessage = ev => {
        lastEvent = Date.now();
        view = JSON.parse(ev.data);
        render();
    };
    source.addEventListener('ping', () => { lastEvent = Date.now(); });
}

listen();

setInterval(() => {
    player.check();
    render();
    // Certaines TV n'ont pas de reconnexion EventSource fiable après une veille.
    const now = Date.now();
    if (now - lastEvent > 25000 && now - lastOpen > 10000) listen();
}, 1000);

/* ── Télécommande ──────────────────────────────────────────────────── */

const isFull = () => root.classList.contains('full');

function openFull() {
    if (isFull()) return;
    flag('full', true);
    history.pushState({full: true}, ''); // la touche Retour de la TV referme la vue
    if (root.requestFullscreen) root.requestFullscreen().catch(() => {});
    $('camera').focus();
}
function closeFull() {
    if (!isFull()) return;
    flag('full', false);
    if (document.fullscreenElement) document.exitFullscreen().catch(() => {});
    if (history.state && history.state.full) history.back();
}
function openDialog() {
    $('dialog').hidden = false;
    history.pushState({dialog: true}, '');
}
function closeDialog() {
    if ($('dialog').hidden) return;
    $('dialog').hidden = true;
    if (history.state && history.state.dialog) history.back();
}
window.addEventListener('popstate', () => {
    closeFull();
    closeDialog();
});
document.addEventListener('fullscreenchange', () => {
    if (!document.fullscreenElement) closeFull();
});

$('camera').addEventListener('click', () => isFull() ? closeFull() : openFull());
$('alerts').addEventListener('click', openDialog);
$('dialog').addEventListener('click', closeDialog);

document.addEventListener('keydown', ev => {
    // 10009 : Retour Samsung, 461 : Retour LG
    const code = ev.keyCode;
    const back = ev.key === 'Escape' || ev.key === 'Backspace' || ev.key === 'GoBack' || code === 10009 || code === 461;
    const ok = ev.key === 'Enter' || ev.key === ' ' || code === 13;
    const arrow = code >= 37 && code <= 40;
    if (!back && !ok && !arrow) return;
    flag('keys', true);

    if (!$('dialog').hidden) {
        if (back || ok) closeDialog();
    } else if (isFull()) {
        if (back || ok) closeFull();
    } else if (ok) {
        if (!ev.repeat) (document.activeElement === $('alerts') ? openDialog : openFull)();
    } else if (arrow) {
        const right = code === 39 || code === 40;
        (right && !$('alerts').hidden ? $('alerts') : $('camera')).focus();
    } else {
        return; // Retour depuis l'accueil : laisser la TV quitter la page
    }
    ev.preventDefault();
});
document.addEventListener('pointermove', () => flag('keys', false));
$('camera').focus();
