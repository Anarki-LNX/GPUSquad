// GPUSquad, Projektseite. Alles hier ist Zugabe: Ohne JavaScript bleibt die Seite lesbar.
"use strict";
const $ = (s, o = document) => o.querySelector(s), $$ = (s, o = document) => [...o.querySelectorAll(s)];
const de = document.documentElement.lang === "de";
document.documentElement.classList.add("js");
const ruhig = matchMedia("(prefers-reduced-motion: reduce)");

// Lüfter: Drehzahl aller laufenden Bewegungen, 0 hält sie an.
const luefter = $(".luefter");
let tempo = 1;
function drehen() {
  for (const a of document.getAnimations()) if (["lauf", "anlauf", "takt"].includes(a.animationName) && !(a.timeline && a.timeline.subject)) a.updatePlaybackRate(tempo);
}
luefter.hidden = ruhig.matches;
ruhig.addEventListener("change", () => { luefter.hidden = ruhig.matches; });
luefter.addEventListener("change", (e) => { tempo = Number(e.target.value); drehen(); });

// Rennen: zwei Texte im gemessenen Tempo, Token für Token.
const knopf = $("#rennen"), bahnen = $$(".strom").map((b, i) => ({ token: $$("span", b), rate: [20.7, 39.6][i], da: 0 }));
let bild = 0;
knopf.hidden = false;
knopf.addEventListener("click", () => {
  cancelAnimationFrame(bild);
  const start = performance.now();
  for (const b of bahnen) { b.da = 0; b.token.forEach((t) => { t.className = "noch"; }); }
  (function weiter() {
    const s = (performance.now() - start) / 1000;
    let offen = false;
    for (const b of bahnen) {
      const soll = Math.min(b.token.length, Math.floor(s * b.rate));
      for (; b.da < soll; b.da++) { if (b.da) b.token[b.da - 1].className = ""; b.token[b.da].className = "kopfan"; }
      if (b.da < b.token.length) offen = true; else b.token[b.da - 1].className = "";
    }
    if (offen) bild = requestAnimationFrame(weiter);
    else knopf.textContent = de ? "Noch mal" : "Run it again";
  })();
});

// Squad: vereinfachte Fassung von MakePlan. Größen in GiB.
const karten = [["rx1", 8], ["rx2", 8], ["rx3", 8], ["rx4", 8], ["pc", 16, true], ["lap", 12, true]].map(([id, gb, netz]) => ({
  el: document.getElementById(id), netz: !!netz, platz: gb - 1.3 - (netz ? 1 : 0),
}));
const modelle = { llama: { gb: 1.8, schichten: 28 }, qwen: { gb: 22.1, schichten: 42 }, nemo: { gb: 35.4, schichten: 41 } };
const GESPRAECH = 1;
const zahl = (n) => n.toLocaleString(de ? "de-DE" : "en-GB", { minimumFractionDigits: n % 1 ? 1 : 0 });

// Nur Kombinationen, die wirklich gemessen wurden.
function gemessen(modell, rig, pc, lap) {
  if (modell === "llama" && rig) return [60, 29, true];
  if (modell === "qwen" && rig === 4 && !pc && !lap) return [39.6, 30];
  if (modell === "qwen" && rig && pc && lap) return [44.7, 30];
  if (modell === "nemo" && rig >= 3 && pc && lap) return [24.6, 30];
  if (modell === "nemo" && rig === 4 && pc && !lap) return [20.4, 30];
  return null;
}

function rechnen() {
  const name = $("[name=modell]:checked").value, m = modelle[name], bedarf = m.gb + GESPRAECH, lage = bedarf / m.schichten;
  const an = karten.filter((k) => k.el.getAttribute("aria-pressed") === "true");
  karten.forEach((k) => { k.lagen = 0; k.letzte = false; });
  // Passt es auf eine Karte, bekommt es nur eine, am liebsten eine im Server. Sonst die größte zuerst.
  const allein = an.find((k) => k.platz >= bedarf);
  let rest = m.schichten;
  for (const k of allein ? [allein] : [...an].sort((a, b) => b.platz - a.platz)) {
    k.lagen = Math.min(rest, Math.floor(k.platz / lage));
    rest -= k.lagen;
  }
  const passt = rest === 0, benutzt = an.filter((k) => k.lagen), rig = an.filter((k) => !k.netz);
  // Bleibt nur eine Schicht für den Server, ist das der letzte Rechenschritt.
  for (const k of benutzt) k.letzte = passt && !k.netz && k.lagen === 1;
  const summe = an.reduce((s, k) => s + k.platz, 0);

  $(".regal").style.setProperty("--lage", lage);
  let nr = 0;
  for (const k of karten) $(".lagen", k.el).replaceChildren(...Array.from({ length: k.lagen }, () => {
    const i = document.createElement("i");
    if (k.letzte) i.className = "letzte";
    i.style.setProperty("--i", nr++);
    return i;
  }));

  const stufe = !passt ? "nein" : (summe - bedarf) < bedarf * .15 ? "eng" : "gut";
  $(".urteil").dataset.urteil = stufe;
  $("#urteil").textContent = (de ? { gut: "Passt", eng: "Passt knapp", nein: "Passt nicht" } : { gut: "Fits", eng: "Just fits", nein: "Does not fit" })[stufe];
  const n = benutzt.length, letzter = karten.some((k) => k.letzte);
  $("#grund").textContent = !an.length ? (de ? "Alle Karten sind aus. Schalte eine ein." : "All cards are off. Switch one on.")
    : !passt ? (de ? `${rest} von ${m.schichten} Schichten ${rest === 1 ? "findet" : "finden"} keinen Platz.` : `No room for ${rest} of ${m.schichten} layers.`)
    : (de ? `${m.schichten} Schichten auf ${n} ${n === 1 ? "Karte" : "Karten"}.${letzter ? " Den letzten Schritt macht eine Karte im Server." : ""}`
          : `${m.schichten} layers on ${n} ${n === 1 ? "card" : "cards"}.${letzter ? " One card in the server does the final step." : ""}`);
  const w = passt && gemessen(name, rig.length, an.some((k) => k.el.id === "pc"), an.some((k) => k.el.id === "lap"));
  $("#messwert").textContent = w ? `${zahl(w[0])} ${de ? "Token/s" : "tokens/s"}` : "";
  $("#messtext").textContent = !passt ? "" : !w ? (de ? "Diese Kombination haben wir nicht gemessen." : "We have not measured this combination.")
    : (de ? `gemessen am ${w[1]}.12.2026${w[2] ? ", direkt mit llama.cpp" : ""}` : `measured on ${w[1]} December 2026${w[2] ? ", llama.cpp directly" : ""}`);
}
$(".modelle").hidden = false;
$(".modelle").addEventListener("change", rechnen);
for (const k of karten) k.el.addEventListener("click", () => {
  k.el.setAttribute("aria-pressed", String(k.el.getAttribute("aria-pressed") !== "true"));
  rechnen();
  drehen();
});

// Befehle kopieren
if (navigator.clipboard) for (const pre of $$(".block pre")) {
  const b = document.createElement("button");
  const text = de ? "Kopieren" : "Copy";
  b.type = "button"; b.className = "kopie"; b.textContent = text;
  b.addEventListener("click", async () => {
    try { await navigator.clipboard.writeText(pre.textContent); b.textContent = de ? "Kopiert" : "Copied"; }
    catch { b.textContent = de ? "Bitte von Hand kopieren" : "Please copy by hand"; }
    setTimeout(() => { b.textContent = text; }, 2000);
  });
  pre.after(b);
}
