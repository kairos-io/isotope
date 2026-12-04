/* Sengu home page script: plays the clips while in view, runs the pause
   control and the tour dialog. No clip source is ever set with reduced motion
   or Save-Data; the scenes stay. */
(function () {
  "use strict";
  var conn = navigator.connection;
  if ((window.matchMedia && matchMedia("(prefers-reduced-motion: reduce)").matches) || (conn && conn.saveData)) return;

  var TYPES = [["webm", "video/webm"], ["mp4", "video/mp4"]];
  var KEY = "sengu-motion";

  // A slot is playable when the build wired a WebM or an MP4 to it.
  function hasSource(video) {
    return TYPES.some(function (t) { return video.hasAttribute("data-src-" + t[0]); });
  }

  function addSources(video) {
    if (video.dataset.ready) return;
    video.dataset.ready = "1";
    TYPES.forEach(function (t) {
      var src = video.getAttribute("data-src-" + t[0]);
      if (!src) return;
      var s = document.createElement("source");
      s.src = src; s.type = t[1];
      video.appendChild(s);
    });
    video.load();
  }

  function play(v) {
    var p = v.play();
    if (p && p.catch) p.catch(function () {});
  }

  var paused = false;
  try { paused = localStorage.getItem(KEY) === "paused"; } catch (e) {}

  var videos = Array.prototype.filter.call(document.querySelectorAll("video.clip-video[data-clip]"), hasSource);
  var inView = [];
  var toggle = document.querySelector(".motion-toggle");
  var cssPause = document.getElementById("upd-pause");

  function setPaused(p) {
    paused = p;
    try { localStorage.setItem(KEY, p ? "paused" : "playing"); } catch (e) {}
    if (toggle) {
      toggle.setAttribute("aria-pressed", p ? "true" : "false");
      toggle.querySelector(".mt-pause").hidden = p;
      toggle.querySelector(".mt-play").hidden = !p;
    }
    if (cssPause) { cssPause.checked = p; syncLabel(); }
    videos.forEach(function (v) {
      if (p) v.pause();
      else if (inView.indexOf(v) !== -1) play(v);
    });
  }

  // The scene's own Pause/Play label: the CSS shows one span by the checkbox;
  // the hidden attribute keeps the other one out without CSS.
  function syncLabel() {
    var label = document.querySelector(".upd-toggle");
    if (!label || !cssPause) return;
    label.querySelector(".when-playing").hidden = cssPause.checked;
    label.querySelector(".when-paused").hidden = !cssPause.checked;
  }
  if (cssPause) cssPause.addEventListener("change", syncLabel);

  if ("IntersectionObserver" in window && videos.length) {
    var io = new IntersectionObserver(function (entries) {
      entries.forEach(function (en) {
        var v = en.target, fig = v.closest(".clip"), i = inView.indexOf(v);
        if (en.isIntersecting) {
          if (i === -1) inView.push(v);
          addSources(v);
          if (!v.dataset.bound) {
            v.dataset.bound = "1";
            v.addEventListener("playing", function () { fig.classList.add("is-playing"); });
          }
          if (!paused) play(v);
        } else {
          if (i !== -1) inView.splice(i, 1);
          v.pause();
        }
      });
    }, { threshold: 0.35 });
    videos.forEach(function (v) { io.observe(v); });

    if (toggle) {
      toggle.hidden = false;
      toggle.addEventListener("click", function () { setPaused(!paused); });
      setPaused(paused);
    }
  }

  var dialog = document.getElementById("tour");
  var link = document.querySelector("[data-tour]");
  if (!dialog || !link || typeof dialog.showModal !== "function") return;
  var tv = dialog.querySelector("video");
  var close = dialog.querySelector(".tour-close");
  if (!tv || !hasSource(tv)) return;

  link.addEventListener("click", function (e) {
    e.preventDefault();
    addSources(tv);
    dialog.showModal();
    close.focus();
  });
  close.addEventListener("click", function () { dialog.close(); });
  dialog.addEventListener("close", function () {
    tv.pause();
    link.focus();
  });
})();
