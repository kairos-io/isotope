/* Sengu home page script: plays the clips while in view and runs the tour dialog.
   No clip source is ever set with reduced motion or Save-Data; the scenes stay. */
(function () {
  "use strict";
  var conn = navigator.connection;
  if ((window.matchMedia && matchMedia("(prefers-reduced-motion: reduce)").matches) || (conn && conn.saveData)) return;

  function addSources(video) {
    if (video.dataset.ready) return;
    video.dataset.ready = "1";
    [["webm", "video/webm"], ["mp4", "video/mp4"]].forEach(function (t) {
      var src = video.getAttribute("data-src-" + t[0]);
      if (!src) return;
      var s = document.createElement("source");
      s.src = src; s.type = t[1];
      video.appendChild(s);
    });
    video.load();
  }

  var videos = document.querySelectorAll("video.clip-video[data-src-webm]");
  if ("IntersectionObserver" in window) {
    var io = new IntersectionObserver(function (entries) {
      entries.forEach(function (en) {
        var v = en.target, fig = v.closest(".clip");
        if (en.isIntersecting) {
          addSources(v);
          if (!v.dataset.bound) {
            v.dataset.bound = "1";
            v.addEventListener("playing", function () { fig.classList.add("is-playing"); });
          }
          var p = v.play();
          if (p && p.catch) p.catch(function () {});
        } else {
          v.pause();
        }
      });
    }, { threshold: 0.35 });
    videos.forEach(function (v) { io.observe(v); });
  }

  var dialog = document.getElementById("tour");
  var link = document.querySelector("[data-tour]");
  if (!dialog || !link || typeof dialog.showModal !== "function") return;
  var tv = dialog.querySelector("video");
  var close = dialog.querySelector(".tour-close");
  if (!tv || !tv.hasAttribute("data-src-webm")) return;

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
