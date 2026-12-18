/* Relo site interactions. Everything here is progressive: without JavaScript
   the page still reads top to bottom and every command is selectable text. */
(function () {
  var root = document.documentElement;
  var reduced = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  var motion = root.classList.contains("motion");

  function t(key) {
    return window.relo && window.relo.t ? window.relo.t(key) : key;
  }

  /* ---------- Theme: a circular reveal out of the button that changed it ---------- */

  var themeToggle = document.querySelector("[data-theme-toggle]");

  function currentTheme() {
    return root.dataset.theme === "dark" ? "dark" : "light";
  }

  function applyTheme(theme) {
    root.dataset.theme = theme;
    if (themeToggle) {
      themeToggle.setAttribute("aria-pressed", theme === "dark" ? "true" : "false");
      themeToggle.title = t(theme === "dark" ? "light" : "dark");
    }
  }

  function setTheme(theme, origin) {
    if (typeof document.startViewTransition !== "function" || reduced || !origin) {
      applyTheme(theme);
      return;
    }
    var reach = Math.hypot(Math.max(origin.x, window.innerWidth - origin.x), Math.max(origin.y, window.innerHeight - origin.y));
    var swap = document.startViewTransition(function () { applyTheme(theme); });
    swap.ready.then(function () {
      root.animate(
        { clipPath: ["circle(0px at " + origin.x + "px " + origin.y + "px)", "circle(" + reach + "px at " + origin.x + "px " + origin.y + "px)"] },
        { duration: 620, easing: "cubic-bezier(0.16, 1, 0.3, 1)", pseudoElement: "::view-transition-new(root)" }
      );
    }).catch(function () {});
  }

  applyTheme(currentTheme());

  if (themeToggle) {
    themeToggle.addEventListener("click", function (event) {
      var next = currentTheme() === "dark" ? "light" : "dark";
      var rect = themeToggle.getBoundingClientRect();
      try { localStorage.setItem("relo-theme", next); } catch (e) {}
      setTheme(next, reduced ? null : { x: rect.left + rect.width / 2, y: rect.top + rect.height / 2 });
      if (event.detail > 0) themeToggle.blur();
    });
  }

  /* ---------- Language: a glass popover over the real select ---------- */

  var select = document.getElementById("lang");
  var langBtn = document.getElementById("langBtn");
  var langPop = document.getElementById("langPop");
  var langLabel = document.getElementById("langLabel");

  function buildLang() {
    if (!select || !langPop) return;
    langPop.innerHTML = "";
    Array.prototype.slice.call(select.options).forEach(function (option) {
      var item = document.createElement("button");
      item.type = "button";
      item.className = "lang-item";
      item.setAttribute("role", "option");
      item.lang = option.lang || option.value;
      item.textContent = option.textContent;
      if (option.value === select.value) item.setAttribute("aria-selected", "true");
      item.addEventListener("click", function () {
        select.value = option.value;
        select.dispatchEvent(new Event("change"));
        closeLang();
        if (langBtn) langBtn.focus({ preventScroll: true });
      });
      langPop.appendChild(item);
    });
    syncLang();
  }

  function syncLang() {
    if (!select) return;
    var option = select.options[select.selectedIndex];
    if (option && langLabel) {
      langLabel.textContent = option.textContent;
      langLabel.lang = option.lang || option.value;
    }
    if (langPop) {
      Array.prototype.forEach.call(langPop.children, function (item, index) {
        if (index === select.selectedIndex) item.setAttribute("aria-selected", "true");
        else item.removeAttribute("aria-selected");
      });
    }
  }

  function openLang() {
    langPop.hidden = false;
    langPop.classList.add("is-open");
    langBtn.setAttribute("aria-expanded", "true");
    var active = langPop.querySelector('[aria-selected="true"]') || langPop.firstElementChild;
    if (active) active.focus({ preventScroll: true });
  }

  function closeLang() {
    if (!langPop || langPop.hidden) return;
    langPop.classList.remove("is-open");
    langBtn.setAttribute("aria-expanded", "false");
    langPop.hidden = true;
  }

  if (langBtn && langPop) {
    langBtn.addEventListener("click", function () {
      if (langPop.hidden) openLang();
      else closeLang();
    });
    document.addEventListener("click", function (event) {
      if (langPop.hidden || langPop.contains(event.target) || langBtn.contains(event.target)) return;
      closeLang();
    });
    langPop.addEventListener("keydown", function (event) {
      var items = Array.prototype.slice.call(langPop.children);
      var index = items.indexOf(document.activeElement);
      if (event.key === "ArrowDown") {
        event.preventDefault();
        (items[index + 1] || items[0]).focus();
      } else if (event.key === "ArrowUp") {
        event.preventDefault();
        (items[index - 1] || items[items.length - 1]).focus();
      } else if (event.key === "Escape") {
        closeLang();
        langBtn.focus({ preventScroll: true });
      }
    });
  }

  /* ---------- Copy ---------- */

  function copyText(text) {
    if (navigator.clipboard && navigator.clipboard.writeText) return navigator.clipboard.writeText(text);
    return new Promise(function (resolve, reject) {
      var area = document.createElement("textarea");
      area.value = text;
      area.setAttribute("readonly", "");
      area.style.position = "fixed";
      area.style.left = "-999px";
      document.body.appendChild(area);
      area.select();
      try {
        if (document.execCommand("copy")) resolve();
        else reject(new Error("copy failed"));
      } catch (error) {
        reject(error);
      } finally {
        area.remove();
      }
    });
  }

  function flash(button, ok) {
    var label = t(ok ? "copied" : "failed");
    button.classList.add(ok ? "copied" : "failed");
    button.setAttribute("aria-label", label);
    button.title = label;
    window.setTimeout(function () {
      button.classList.remove("copied", "failed");
      button.setAttribute("aria-label", t("copy"));
      button.title = t("copy");
    }, 1600);
  }

  document.querySelectorAll("[data-copy-btn]").forEach(function (button) {
    button.addEventListener("click", function () {
      var block = button.closest(".command, .cmd");
      var code = block && block.querySelector("[data-copy]");
      if (!code) return;
      copyText(code.textContent).then(function () { flash(button, true); }, function () { flash(button, false); });
    });
  });

  /* ---------- Install: tabs with a sliding lens ---------- */

  var tabs = Array.prototype.slice.call(document.querySelectorAll('.os-tabs [role="tab"]'));

  function moveLens(tab, animate) {
    var lens = tab.parentElement.querySelector(".os-lens");
    if (!lens) return;
    lens.classList.toggle("no-anim", !animate);
    lens.style.setProperty("--x", (tab.offsetLeft - 4) + "px");
    lens.style.setProperty("--w", tab.offsetWidth + "px");
    if (animate && motion) {
      lens.classList.remove("moving");
      void lens.offsetWidth;
      lens.classList.add("moving");
    }
  }

  function selectOs(tab, animate, focus) {
    var scope = tab.closest("section") || document;
    scope.querySelectorAll('.os-tabs [role="tab"]').forEach(function (peer) {
      var on = peer === tab;
      peer.setAttribute("aria-selected", on ? "true" : "false");
      peer.tabIndex = on ? 0 : -1;
      if (on) {
        moveLens(peer, animate);
        if (focus) peer.focus({ preventScroll: true });
      }
    });
    scope.querySelectorAll(".os-panel").forEach(function (panel) {
      var on = panel.id === "panel-" + tab.dataset.os;
      panel.hidden = !on;
      if (on) {
        panel.classList.remove("is-in");
        void panel.offsetWidth;
        panel.classList.add("is-in");
      }
    });
  }

  tabs.forEach(function (tab) {
    tab.addEventListener("click", function () { selectOs(tab, true, false); });
    tab.addEventListener("keydown", function (event) {
      var group = Array.prototype.slice.call((tab.closest("section") || document).querySelectorAll('.os-tabs [role="tab"]'));
      var index = group.indexOf(tab);
      var next = null;
      if (event.key === "ArrowRight") next = group[(index + 1) % group.length];
      else if (event.key === "ArrowLeft") next = group[(index - 1 + group.length) % group.length];
      else if (event.key === "Home") next = group[0];
      else if (event.key === "End") next = group[group.length - 1];
      if (!next) return;
      event.preventDefault();
      selectOs(next, true, true);
    });
  });

  function guessOs() {
    var platform = "";
    try { if (navigator.userAgentData && navigator.userAgentData.platform) platform = navigator.userAgentData.platform; } catch (e) {}
    platform = (platform || navigator.platform || navigator.userAgent || "").toLowerCase();
    if (platform.indexOf("mac") >= 0 || platform.indexOf("darwin") >= 0) return "macos";
    if (platform.indexOf("win") >= 0) return "windows";
    if (platform.indexOf("linux") >= 0 || platform.indexOf("x11") >= 0) return "linux";
    return "macos";
  }

  function placeLenses() {
    document.querySelectorAll(".os-tabs").forEach(function (list) {
      var active = list.querySelector('[role="tab"][aria-selected="true"]');
      if (active) moveLens(active, false);
    });
  }

  /* ---------- Marquees: the same marks the console ships, doubled for a seamless loop ---------- */

  var TOOLS = [["claude-code", "Claude Code"], ["codex", "Codex CLI"], ["cursor", "Cursor"], ["grok-build", "Grok Build"], ["opencode", "OpenCode"], ["cline", "Cline"], ["pi", "Pi"], ["omp", "Oh My Pi"], ["hermes", "Hermes"], ["openclaw", "OpenClaw"], ["kimi-code-plan-cn", "Kimi Code"], ["dsh", "DeepSeek Harness"], ["mcode", "MiniMax Code"], ["zcode", "ZCode"], ["raycast", "Raycast"], ["anthropic", "Claude Desktop"]];
  var PROVIDERS = [["anthropic", "Anthropic"], ["openai", "OpenAI"], ["google", "Google"], ["deepseek", "DeepSeek"], ["xai", "xAI"], ["groq", "Groq"], ["mistral", "Mistral"], ["moonshotai-cn", "Moonshot AI"], ["amazon-bedrock", "Amazon Bedrock"], ["azure", "Azure"], ["openrouter", "OpenRouter"], ["togetherai", "Together AI"], ["github-copilot", "GitHub Copilot"]];

  function fillBelt(id, list) {
    var el = document.getElementById(id);
    if (!el) return;
    var html = "";
    list.concat(list).forEach(function (item, index) {
      html += '<span class="chip"' + (index >= list.length ? ' aria-hidden="true"' : "") + '><span class="mark"><img src="media/logos/' + item[0] + '.svg" alt="" width="16" height="16" loading="lazy"></span>' + item[1] + "</span>";
    });
    el.innerHTML = html;
  }

  fillBelt("beltTools", TOOLS);
  fillBelt("beltProviders", PROVIDERS);

  /* ---------- Reveal on scroll, armed only here so a failed script shows everything ---------- */

  if (motion && "IntersectionObserver" in window) {
    root.classList.add("armed");
    var io = new IntersectionObserver(function (entries) {
      entries.forEach(function (entry) {
        if (!entry.isIntersecting) return;
        entry.target.classList.add("in");
        io.unobserve(entry.target);
      });
    }, { rootMargin: "0px 0px -10% 0px" });
    document.querySelectorAll(".reveal, .step").forEach(function (el) { io.observe(el); });
  } else {
    document.querySelectorAll(".step").forEach(function (el) { el.classList.add("in"); });
  }

  /* ---------- Pointer sheen on glass ---------- */

  if (motion && !window.matchMedia("(pointer: coarse)").matches) {
    var glass = document.querySelectorAll(".stage, .panel, .step, .btn, .cmd, .hub-core, .nav");
    document.addEventListener("pointermove", function (event) {
      glass.forEach(function (el) {
        var r = el.getBoundingClientRect();
        if (event.clientX < r.left - 200 || event.clientX > r.right + 200 || event.clientY < r.top - 200 || event.clientY > r.bottom + 200) return;
        el.style.setProperty("--mx", (event.clientX - r.left) + "px");
        el.style.setProperty("--my", (event.clientY - r.top) + "px");
      });
    }, { passive: true });
  }

  /* ---------- Route: wires drawn from real node positions, one request at a time ---------- */

  var route = document.getElementById("route");
  var svg = document.getElementById("wires");

  if (route && svg) {
    var left = [].slice.call(document.querySelectorAll("#tools .node"));
    var right = [].slice.call(document.querySelectorAll("#providers .node"));
    var hub = document.getElementById("hub");
    var core = hub.querySelector(".hub-core");
    var xlate = document.getElementById("xlate");
    var log = document.getElementById("log");
    var NS = "http://www.w3.org/2000/svg";
    var wiresL = [];
    var wiresR = [];

    var anchor = function (el, side) {
      var r = el.getBoundingClientRect();
      var b = route.getBoundingClientRect();
      return { x: (side === "r" ? r.right : r.left) - b.left, y: r.top + r.height / 2 - b.top };
    };
    var curve = function (a, b) {
      var mx = (a.x + b.x) / 2;
      return "M" + a.x + "," + a.y + " C" + mx + "," + a.y + " " + mx + "," + b.y + " " + b.x + "," + b.y;
    };
    var wire = function (d) {
      var p = document.createElementNS(NS, "path");
      p.setAttribute("class", "wire");
      p.setAttribute("d", d);
      svg.appendChild(p);
      return p;
    };
    var draw = function () {
      var on = [wiresL, wiresR].map(function (list) {
        return list.map(function (p) { return p.classList.contains("on"); });
      });
      svg.innerHTML = "";
      var hl = anchor(core, "l");
      var hr = anchor(core, "r");
      wiresL = left.map(function (n) { return wire(curve(anchor(n, "r"), hl)); });
      wiresR = right.map(function (n) { return wire(curve(hr, anchor(n, "l"))); });
      [wiresL, wiresR].forEach(function (list, k) {
        list.forEach(function (p, i) { if (on[k][i]) p.classList.add("on"); });
      });
    };
    draw();
    new ResizeObserver(draw).observe(route);

    var ready = function () { xlate.textContent = t("ready"); };

    if (!motion) {
      left[0].classList.add("on");
      right[0].classList.add("on");
      wiresL[0].classList.add("on");
      wiresR[0].classList.add("on");
      xlate.textContent = left[0].dataset.proto + " → " + right[0].dataset.proto;
    } else {
      var packet = document.createElement("span");
      packet.className = "packet";
      route.appendChild(packet);

      var travel = function (d, reverse, ms) {
        packet.style.offsetPath = 'path("' + d + '")';
        return packet.animate(
          [{ offsetDistance: reverse ? "100%" : "0%", opacity: 0 }, { opacity: 1, offset: 0.12 }, { opacity: 1, offset: 0.88 }, { offsetDistance: reverse ? "0%" : "100%", opacity: 0 }],
          { duration: ms, easing: "cubic-bezier(.45,0,.25,1)", fill: "forwards" }
        ).finished;
      };
      var wait = function (ms) { return new Promise(function (resolve) { setTimeout(resolve, ms); }); };
      var pad = function (n) { return String(n).padStart(2, "0"); };
      var addLog = function (tool, provider, model) {
        var d = new Date();
        var row = document.createElement("div");
        row.className = "log-row new";
        var tokens = (800 + Math.floor(Math.random() * 4200)).toLocaleString("en");
        row.innerHTML = "<span>" + pad(d.getHours()) + ":" + pad(d.getMinutes()) + ":" + pad(d.getSeconds()) + "</span><span></span><span class=\"tok\">" + tokens + " tok</span><span class=\"status\">200</span>";
        row.children[1].textContent = tool + " → " + provider + " · " + model;
        log.insertBefore(row, log.firstChild);
        while (log.children.length > 4) log.removeChild(log.lastChild);
      };

      var i = 0;
      var running = true;
      var busy = false;
      var loop = async function () {
        if (busy) return;
        busy = true;
        while (running) {
          var a = i % left.length;
          var b = (i * 3 + 1) % right.length;
          i++;
          var tool = left[a];
          var prov = right[b];
          tool.classList.add("on");
          wiresL[a].classList.add("on");
          xlate.textContent = tool.dataset.proto;
          await travel(wiresL[a].getAttribute("d"), false, 900);
          hub.classList.remove("pulse");
          void hub.offsetWidth;
          hub.classList.add("pulse");
          xlate.textContent = tool.dataset.proto + " → " + prov.dataset.proto;
          await wait(260);
          prov.classList.add("on");
          wiresR[b].classList.add("on");
          await travel(wiresR[b].getAttribute("d"), false, 900);
          packet.classList.add("back");
          await travel(wiresR[b].getAttribute("d"), true, 700);
          await travel(wiresL[a].getAttribute("d"), true, 700);
          packet.classList.remove("back");
          addLog(tool.querySelector(".name").textContent, prov.querySelector(".name").textContent, prov.dataset.model);
          tool.classList.remove("on");
          prov.classList.remove("on");
          wiresL[a].classList.remove("on");
          wiresR[b].classList.remove("on");
          ready();
          await wait(700);
        }
        busy = false;
      };
      document.addEventListener("visibilitychange", function () {
        running = !document.hidden;
        if (running) loop();
      });
      window.setTimeout(loop, 900);
    }
  }

  /* ---------- Boot ---------- */

  buildLang();
  var os = guessOs();
  document.querySelectorAll(".os-tabs").forEach(function (list) {
    var tab = list.querySelector('[role="tab"][data-os="' + os + '"], [role="tab"][data-os$="-' + os + '"]');
    if (tab) selectOs(tab, false, false);
  });
  placeLenses();

  document.addEventListener("relo:lang", function () {
    syncLang();
    applyTheme(currentTheme());
    placeLenses();
  });
  window.addEventListener("resize", placeLenses);
  window.setTimeout(placeLenses, 400);
  if (document.fonts && document.fonts.ready) document.fonts.ready.then(placeLenses);
})();

