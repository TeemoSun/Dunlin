(function () {
  var root = document.documentElement;
  var params = new URLSearchParams(window.location.search);

  function safeStorageSet(key, value) {
    try { window.localStorage.setItem(key, value); } catch (error) {}
  }

  var themeToggle = document.getElementById("themeToggle");

  function syncThemeLabel() {
    var next = root.dataset.theme === "dark" ? "light" : "dark";
    if (themeToggle) {
      themeToggle.setAttribute("aria-label", "Switch to " + next + " theme");
      themeToggle.setAttribute("title", "Switch to " + next + " theme");
    }
  }

  syncThemeLabel();

  if (themeToggle) {
    themeToggle.addEventListener("click", function () {
      root.dataset.theme = root.dataset.theme === "dark" ? "light" : "dark";
      safeStorageSet("dunlin-demo-theme", root.dataset.theme);
      syncThemeLabel();
    });
  }

  var modeButtons = Array.prototype.slice.call(document.querySelectorAll("[data-mode]"));
  var views = Array.prototype.slice.call(document.querySelectorAll("[data-view]"));

  function setMode(mode) {
    if (!mode || !views.some(function (view) { return view.dataset.view === mode; })) return;
    modeButtons.forEach(function (button) {
      var active = button.dataset.mode === mode;
      button.classList.toggle("is-active", active);
      button.setAttribute("aria-selected", String(active));
    });
    views.forEach(function (view) {
      view.hidden = view.dataset.view !== mode;
    });
  }

  modeButtons.forEach(function (button) {
    button.addEventListener("click", function () { showHost(button.dataset.mode); });
  });

  var tabs = Array.prototype.slice.call(document.querySelectorAll("[data-session]"));
  var sessionPanels = Array.prototype.slice.call(document.querySelectorAll("[data-session-panel]"));

  function setSession(session) {
    if (!session || !sessionPanels.some(function (panel) { return panel.dataset.sessionPanel === session; })) return;
    tabs.forEach(function (tab) {
      var active = tab.dataset.session === session;
      tab.classList.toggle("is-active", active);
      tab.setAttribute("aria-selected", String(active));
    });
    sessionPanels.forEach(function (panel) {
      panel.hidden = panel.dataset.sessionPanel !== session;
    });
  }

  tabs.forEach(function (tab) {
    tab.addEventListener("click", function () { setSession(tab.dataset.session); });
  });

  var requestedView = params.get("view");
  var requestedSession = params.get("session");

  if (requestedView === "terminal" || requestedView === "files" || requestedView === "monitor") {
    setMode(requestedView);
  }
  if (requestedSession) {
    setSession(requestedSession);
  }

  var menuButton = document.getElementById("menuButton");
  var rail = document.getElementById("rail");
  var railBackdrop = document.getElementById("railBackdrop");

  function setDrawer(open) {
    if (!rail || !railBackdrop || !menuButton) return;
    rail.classList.toggle("is-open", open);
    railBackdrop.classList.toggle("is-open", open);
    menuButton.setAttribute("aria-expanded", String(open));
    if (open) {
      var firstControl = rail.querySelector("button");
      if (firstControl) firstControl.focus();
    }
  }

  if (menuButton) {
    menuButton.addEventListener("click", function () {
      setDrawer(!rail.classList.contains("is-open"));
    });
  }
  if (railBackdrop) {
    railBackdrop.addEventListener("click", function () {
      setDrawer(false);
      if (menuButton) menuButton.focus();
    });
  }
  document.addEventListener("keydown", function (event) {
    if (event.key === "Escape" && rail && rail.classList.contains("is-open")) {
      setDrawer(false);
      if (menuButton) menuButton.focus();
    }
  });
  if (window.matchMedia) {
    var desktopQuery = window.matchMedia("(min-width: 981px)");
    if (desktopQuery.addEventListener) {
      desktopQuery.addEventListener("change", function (event) {
        if (event.matches) setDrawer(false);
      });
    }
  }

  var rangeButtons = Array.prototype.slice.call(document.querySelectorAll("[data-range]"));
  var rangeCaption = document.getElementById("rangeCaption");
  var signalAxis = document.getElementById("signalAxis");

  var signalDefs = {
    cpu: { max: 100 },
    memory: { max: 8 },
    network: { max: 6 }
  };

  var signalData = {
    "1h": {
      cpu: [14, 17, 16, 19, 22, 21, 19, 25, 34, 76, 38, 24, 18],
      memory: [5.1, 5.2, 5.3, 5.4, 5.4, 5.5, 5.5, 5.6, 5.9, 6.2, 5.9, 5.7, 5.6],
      network: [1.1, 1.3, 1.2, 1.5, 1.8, 1.7, 1.5, 1.6, 2.4, 5.4, 3.0, 2.2, 1.9]
    },
    "24h": {
      cpu: [12, 15, 22, 29, 34, 41, 56, 76, 62, 48, 34, 24, 18],
      memory: [5.2, 5.2, 5.3, 5.4, 5.6, 5.8, 6.2, 6.4, 6.0, 5.8, 5.7, 5.7, 5.6],
      network: [1.0, 1.2, 1.5, 1.8, 2.2, 2.8, 3.6, 5.4, 4.2, 3.0, 2.4, 2.1, 1.9]
    },
    "7d": {
      cpu: [18, 20, 26, 34, 31, 44, 61, 76, 52, 36, 27, 21, 18],
      memory: [5.3, 5.4, 5.5, 5.6, 5.7, 5.9, 6.1, 6.3, 6.0, 5.8, 5.7, 5.6, 5.6],
      network: [1.2, 1.4, 1.6, 2.0, 2.5, 3.3, 4.6, 5.4, 3.8, 2.8, 2.2, 2.0, 1.9]
    }
  };

  var rangeTitles = {
    "1h": "Last 60 minutes",
    "24h": "Last 24 hours",
    "7d": "Last 7 days"
  };

  var axisLabels = {
    "1h": ["13:32", "13:47", "14:02", "14:17", "14:32"],
    "24h": ["14:32", "20:32", "02:32", "08:32", "now"],
    "7d": ["Dec 24", "Dec 26", "Dec 28", "Dec 30", "now"]
  };

  function signalPoints(values, max) {
    var last = values.length - 1;
    return values.map(function (value, index) {
      var x = last === 0 ? 0 : (index / last) * 100;
      var y = 100 - (Math.max(0, Math.min(value, max)) / max) * 92 - 4;
      return [x, y];
    });
  }

  function formatPoint(value) {
    return (Math.round(value * 100) / 100).toString();
  }

  function smoothSignalPath(points) {
    if (!points.length) return "";
    var path = "M" + formatPoint(points[0][0]) + " " + formatPoint(points[0][1]);
    for (var index = 0; index < points.length - 1; index++) {
      var before = points[index - 1] || points[index];
      var current = points[index];
      var next = points[index + 1];
      var after = points[index + 2] || next;
      var c1x = current[0] + (next[0] - before[0]) / 6;
      var c1y = current[1] + (next[1] - before[1]) / 6;
      var c2x = next[0] - (after[0] - current[0]) / 6;
      var c2y = next[1] - (after[1] - current[1]) / 6;
      path += " C" + formatPoint(c1x) + " " + formatPoint(c1y) + " " + formatPoint(c2x) + " " + formatPoint(c2y) + " " + formatPoint(next[0]) + " " + formatPoint(next[1]);
    }
    return path;
  }

  function renderSignalRange(range) {
    if (!signalData[range]) return;
    Object.keys(signalData[range]).forEach(function (signal) {
      var row = document.querySelector('[data-signal="' + signal + '"]');
      if (!row) return;
      var points = signalPoints(signalData[range][signal], signalDefs[signal].max);
      var line = smoothSignalPath(points);
      var lineNode = row.querySelector(".signal-line");
      var areaNode = row.querySelector(".signal-area");
      if (lineNode) lineNode.setAttribute("d", line);
      if (areaNode) areaNode.setAttribute("d", line + " L 100 100 L 0 100 Z");
    });
    if (rangeCaption) rangeCaption.textContent = rangeTitles[range];
    if (signalAxis) {
      signalAxis.textContent = "";
      axisLabels[range].forEach(function (label) {
        var span = document.createElement("span");
        span.textContent = label;
        signalAxis.appendChild(span);
      });
    }
    rangeButtons.forEach(function (button) {
      var active = button.dataset.range === range;
      button.classList.toggle("is-active", active);
      button.setAttribute("aria-pressed", String(active));
    });
  }

  rangeButtons.forEach(function (button) {
    button.addEventListener("click", function () {
      renderSignalRange(button.dataset.range);
    });
  });

  if (rangeButtons.length) {
    var requestedRange = params.get("range");
    renderSignalRange(signalData[requestedRange] ? requestedRange : "1h");
  }

  var controlBack = document.getElementById("controlBack");
  var topbar = document.querySelector(".topbar");
  var appElement = document.querySelector(".app");
  var hostTitleElement = document.querySelector(".host-title");
  var hostSubElement = document.querySelector(".host-sub");
  var originalHostTitle = hostTitleElement ? hostTitleElement.textContent : "";
  var originalHostSub = hostSubElement ? hostSubElement.innerHTML : "";
  var currentHostMode = requestedView === "files" || requestedView === "monitor" ? requestedView : "terminal";
  var controlTriggers = Array.prototype.slice.call(document.querySelectorAll("[data-control]"));

  var controlPages = {
    servers: {
      title: "Servers",
      subtitle: "SSH hosts, groups and credentials"
    },
    keys: {
      title: "API keys",
      subtitle: "Scoped access for the Agent API"
    },
    audit: {
      title: "Audit log",
      subtitle: "Sign-ins, host changes, sessions and API activity"
    },
    settings: {
      title: "Settings",
      subtitle: "Security, sessions and appearance"
    }
  };

  function showHost(mode) {
    if (mode !== "terminal" && mode !== "files" && mode !== "monitor") {
      mode = "terminal";
    }
    currentHostMode = mode;
    setMode(mode);
    if (topbar) topbar.classList.remove("is-control");
    if (controlBack) controlBack.hidden = true;
    if (appElement) appElement.classList.remove("is-control");
    if (hostTitleElement) hostTitleElement.textContent = originalHostTitle;
    if (hostSubElement) hostSubElement.innerHTML = originalHostSub;
    controlTriggers.forEach(function (trigger) {
      trigger.classList.remove("is-active");
    });
  }

  function showControl(page) {
    if (!controlPages[page]) return;
    setMode(page);
    if (topbar) topbar.classList.add("is-control");
    if (controlBack) controlBack.hidden = false;
    if (appElement) appElement.classList.add("is-control");
    if (hostTitleElement) hostTitleElement.textContent = controlPages[page].title;
    if (hostSubElement) hostSubElement.textContent = controlPages[page].subtitle;
    controlTriggers.forEach(function (trigger) {
      trigger.classList.toggle("is-active", trigger.dataset.control === page);
    });
    if (rail && rail.classList.contains("is-open")) {
      setDrawer(false);
    }
  }

  controlTriggers.forEach(function (trigger) {
    trigger.addEventListener("click", function () {
      showControl(trigger.dataset.control);
    });
  });

  if (controlBack) {
    controlBack.addEventListener("click", function () {
      showHost(currentHostMode);
    });
  }

  var requestedPage = params.get("page");
  if (requestedPage && controlPages[requestedPage]) {
    showControl(requestedPage);
  }

  Array.prototype.slice.call(document.querySelectorAll("form")).forEach(function (form) {
    form.addEventListener("submit", function (event) {
      event.preventDefault();
    });
  });
})();
