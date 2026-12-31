(function () {
  var root = document.documentElement;
  var params = new URLSearchParams(window.location.search);

  function safeStorageSet(key, value) {
    try { window.localStorage.setItem(key, value); } catch (error) {}
  }

  var themeToggles = Array.prototype.slice.call(document.querySelectorAll("[data-theme-toggle]"));

  function syncThemeLabel() {
    var next = root.dataset.theme === "dark" ? "light" : "dark";
    themeToggles.forEach(function (button) {
      button.setAttribute("aria-label", "Switch to " + next + " theme");
      button.setAttribute("title", "Switch to " + next + " theme");
    });
  }

  syncThemeLabel();

  themeToggles.forEach(function (button) {
    button.addEventListener("click", function () {
      root.dataset.theme = root.dataset.theme === "dark" ? "light" : "dark";
      safeStorageSet("dunlin-demo-theme", root.dataset.theme);
      syncThemeLabel();
    });
  });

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


  /* ---------- Auth + host key flows ---------- */

  var flowScreens = Array.prototype.slice.call(document.querySelectorAll("[data-flow-screen]"));
  var flowAlerts = Array.prototype.slice.call(document.querySelectorAll("[data-flow-error]"));
  var setupTokenField = document.querySelector("[data-setup-token-field]");
  var setupTokenOff = document.querySelector("[data-setup-token-off]");
  var flowNext = {
    setup: "",
    login: "totp",
    totp: "",
    enroll: "recovery",
    recovery: "",
    hostkey: ""
  };

  function hideFlowAlerts() {
    flowAlerts.forEach(function (alert) {
      alert.hidden = true;
    });
  }

  function showFlow(name) {
    var exists = flowScreens.some(function (screen) {
      return screen.dataset.flowScreen === name;
    });
    if (!exists) return;
    root.dataset.flow = name;
    hideFlowAlerts();
    var totpForm = document.querySelector('[data-flow-form="totp"]');
    if (totpForm) totpForm.hidden = false;
    var exhaustedCta = document.querySelector("[data-exhausted-cta]");
    if (exhaustedCta) exhaustedCta.hidden = true;
    var totpSwitch = document.querySelector("[data-totp-switch]");
    if (totpSwitch) totpSwitch.hidden = false;
    if (name === "totp") {
      var totpLede = document.querySelector("[data-totp-lede]");
      if (totpLede) {
        totpLede.textContent = "Enter the current 6-digit code from the authenticator app you use for Dunlin.";
      }
      codeModes.forEach(function (block) {
        block.hidden = block.dataset.codeMode !== "totp";
      });
    }
    window.scrollTo(0, 0);
  }

  function exitFlow(target) {
    delete root.dataset.flow;
    hideFlowAlerts();
    window.scrollTo(0, 0);
    if (target && controlPages[target]) {
      showControl(target);
    } else {
      showHost(currentHostMode);
    }
  }

  Array.prototype.slice.call(document.querySelectorAll("[data-flow-to]")).forEach(function (button) {
    button.addEventListener("click", function () {
      showFlow(button.dataset.flowTo);
    });
  });

  Array.prototype.slice.call(document.querySelectorAll("[data-flow-exit]")).forEach(function (button) {
    button.addEventListener("click", function () {
      exitFlow(button.dataset.flowExit);
    });
  });

  Array.prototype.slice.call(document.querySelectorAll("[data-flow-form]")).forEach(function (form) {
    form.addEventListener("submit", function (event) {
      event.preventDefault();
      var next = flowNext[form.dataset.flowForm];
      if (next) {
        showFlow(next);
      } else {
        exitFlow("");
      }
    });
  });

  var codeModes = Array.prototype.slice.call(document.querySelectorAll("[data-code-mode]"));

  function setCodeMode(mode) {
    codeModes.forEach(function (block) {
      block.hidden = block.dataset.codeMode !== mode;
    });
    var lede = document.querySelector("[data-totp-lede]");
    if (lede) {
      lede.textContent = mode === "recovery"
        ? "Enter one of the 10 recovery codes you saved when you turned on two-step verification."
        : "Enter the current 6-digit code from the authenticator app you use for Dunlin.";
    }
    var input = document.querySelector('[data-code-mode="' + mode + '"] input');
    if (input) input.focus();
  }

  Array.prototype.slice.call(document.querySelectorAll("[data-code-toggle]")).forEach(function (button) {
    button.addEventListener("click", function () {
      setCodeMode(button.dataset.codeToggle);
    });
  });

  if (setupTokenField) {
    var setupTokenRequired = params.get("setup_token") === "1";
    setupTokenField.hidden = !setupTokenRequired;
    if (setupTokenOff) setupTokenOff.hidden = setupTokenRequired;
  }

  var requestedFlow = params.get("flow");
  var requestedFlowError = params.get("error");
  if (requestedFlow) {
    showFlow(requestedFlow);
    if (requestedFlowError && root.dataset.flow) {
      var flowErrorBlock = document.querySelector(
        '.flow-screen[data-flow-screen="' + requestedFlow + '"] [data-flow-error="' + requestedFlowError + '"]'
      );
      if (flowErrorBlock) flowErrorBlock.hidden = false;
    }
  }

  if (requestedFlow === "totp" && params.get("mode") === "recovery") {
    setCodeMode("recovery");
  }

  if (requestedFlow === "totp" && requestedFlowError === "exhausted") {
    var exhaustedForm = document.querySelector('[data-flow-form="totp"]');
    var exhaustedCta = document.querySelector("[data-exhausted-cta]");
    var exhaustedSwitch = document.querySelector("[data-totp-switch]");
    var exhaustedLede = document.querySelector("[data-totp-lede]");
    if (exhaustedForm) exhaustedForm.hidden = true;
    if (exhaustedCta) exhaustedCta.hidden = false;
    if (exhaustedSwitch) exhaustedSwitch.hidden = true;
    if (exhaustedLede) {
      exhaustedLede.textContent = "This sign-in challenge has ended. Start again with your password to get a new 5-minute challenge.";
    }
  }

  /* ---------- Sessions drawer ---------- */

  var sessionsDrawer = document.getElementById("sessionsDrawer");
  var drawerBackdrop = document.getElementById("drawerBackdrop");
  var lastDrawerTrigger = null;

  function setSessionsDrawer(open) {
    if (!sessionsDrawer || !drawerBackdrop) return;
    if (open) {
      lastDrawerTrigger = document.activeElement;
      sessionsDrawer.hidden = false;
      drawerBackdrop.hidden = false;
      var closeButton = sessionsDrawer.querySelector("[data-close-panel]");
      if (closeButton) closeButton.focus();
    } else {
      sessionsDrawer.hidden = true;
      drawerBackdrop.hidden = true;
      if (lastDrawerTrigger && typeof lastDrawerTrigger.focus === "function") {
        lastDrawerTrigger.focus();
      }
      lastDrawerTrigger = null;
    }
  }

  Array.prototype.slice.call(document.querySelectorAll('[data-open-panel="sessions"]')).forEach(function (button) {
    button.addEventListener("click", function () {
      setSessionsDrawer(true);
    });
  });

  Array.prototype.slice.call(document.querySelectorAll('[data-close-panel="sessions"]')).forEach(function (button) {
    button.addEventListener("click", function () {
      setSessionsDrawer(false);
    });
  });

  if (drawerBackdrop) {
    drawerBackdrop.addEventListener("click", function () {
      setSessionsDrawer(false);
    });
  }

  /* ---------- Close-tab dialog ---------- */

  var closeTabDialog = document.getElementById("closeTabDialog");
  var closeTabBackdrop = document.getElementById("closeTabBackdrop");
  var closeTabTitle = document.getElementById("closeTabTitle");
  var lastDialogTrigger = null;

  function setCloseTabDialog(open, sessionName) {
    if (!closeTabDialog || !closeTabBackdrop) return;
    if (open) {
      lastDialogTrigger = document.activeElement;
      if (closeTabTitle && sessionName) {
        closeTabTitle.textContent = "Close the " + sessionName + " session tab?";
      }
      closeTabDialog.hidden = false;
      closeTabBackdrop.hidden = false;
      var defaultChoice = closeTabDialog.querySelector('input[name="closeAction"]:checked');
      if (defaultChoice) defaultChoice.focus();
    } else {
      closeTabDialog.hidden = true;
      closeTabBackdrop.hidden = true;
      if (lastDialogTrigger && typeof lastDialogTrigger.focus === "function") {
        lastDialogTrigger.focus();
      }
      lastDialogTrigger = null;
    }
  }

  Array.prototype.slice.call(document.querySelectorAll(".session-tab .tab-close")).forEach(function (closeIcon) {
    closeIcon.addEventListener("click", function (event) {
      event.stopPropagation();
      var tab = closeIcon.closest(".session-tab");
      setCloseTabDialog(true, tab ? tab.dataset.session : "main");
    });
  });

  Array.prototype.slice.call(document.querySelectorAll("[data-dialog-close]")).forEach(function (button) {
    button.addEventListener("click", function () {
      setCloseTabDialog(false);
    });
  });

  Array.prototype.slice.call(document.querySelectorAll("[data-dialog-confirm]")).forEach(function (button) {
    button.addEventListener("click", function () {
      setCloseTabDialog(false);
    });
  });

  if (closeTabBackdrop) {
    closeTabBackdrop.addEventListener("click", function () {
      setCloseTabDialog(false);
    });
  }

  document.addEventListener("keydown", function (event) {
    if (event.key !== "Escape") return;
    if (closeTabDialog && !closeTabDialog.hidden) {
      setCloseTabDialog(false);
    } else if (sessionsDrawer && !sessionsDrawer.hidden) {
      setSessionsDrawer(false);
    }
  });

  /* ---------- SFTP details, selection and transfers ---------- */

  var sftpButtons = Array.prototype.slice.call(document.querySelectorAll("[data-sftp-panel]"));
  var sftpPanes = Array.prototype.slice.call(document.querySelectorAll("[data-sftp-pane]"));

  function setSftpPanel(name) {
    var exists = sftpPanes.some(function (pane) {
      return pane.dataset.sftpPane === name;
    });
    if (!exists) return;
    sftpButtons.forEach(function (button) {
      var active = button.dataset.sftpPanel === name;
      button.classList.toggle("is-active", active);
      button.setAttribute("aria-selected", String(active));
    });
    sftpPanes.forEach(function (pane) {
      pane.hidden = pane.dataset.sftpPane !== name;
    });
  }

  sftpButtons.forEach(function (button) {
    button.addEventListener("click", function () {
      setSftpPanel(button.dataset.sftpPanel);
    });
  });

  var fileRows = Array.prototype.slice.call(document.querySelectorAll(".file-row"));
  var fileAllCheck = document.querySelector(".file-check-all");
  var fileMulti = document.querySelector("[data-file-multi]");
  var multiCount = document.querySelector("[data-multi-count]");
  var fileDetailName = document.querySelector("[data-detail-name]");
  var fileDetailKind = document.querySelector("[data-detail-kind]");
  var fileDetailPath = document.querySelector("[data-detail-path]");
  var fileDetailSize = document.querySelector("[data-detail-size]");
  var fileDetailModified = document.querySelector("[data-detail-modified]");
  var fileDetailPerm = document.querySelector("[data-detail-perm]");
  var filePreview = document.querySelector('[data-detail-action="preview"]');
  var fileDownload = document.querySelector('[data-detail-action="download"]');

  function updateFileDetail(row) {
    if (!row) return;
    var kind = row.dataset.fileKind;
    var kindLabels = { folder: "Folder", archive: "Archive", text: "Text file" };
    if (fileDetailName) fileDetailName.textContent = row.dataset.fileName;
    if (fileDetailKind) fileDetailKind.textContent = (kindLabels[kind] || "File") + " · selected";
    if (fileDetailPath) fileDetailPath.textContent = row.dataset.filePath;
    if (fileDetailSize) fileDetailSize.textContent = row.dataset.fileSize;
    if (fileDetailModified) fileDetailModified.textContent = row.dataset.fileModified;
    if (fileDetailPerm) fileDetailPerm.textContent = row.dataset.filePerm;
    if (filePreview) {
      filePreview.hidden = kind === "folder";
      if (kind === "text") {
        filePreview.removeAttribute("aria-disabled");
        filePreview.setAttribute("title", "Preview this file read-only.");
      } else {
        filePreview.setAttribute("aria-disabled", "true");
        filePreview.setAttribute("title", "Preview is available for text and images.");
      }
    }
    if (fileDownload) fileDownload.hidden = kind === "folder";
  }

  function syncFileSelection() {
    var checkedRows = [];
    fileRows.forEach(function (row) {
      var check = row.querySelector(".file-check");
      var checked = check.checked;
      row.classList.toggle("is-selected", checked);
      if (checked) checkedRows.push(row);
    });
    if (fileAllCheck) {
      fileAllCheck.checked = checkedRows.length > 0 && checkedRows.length === fileRows.length;
      fileAllCheck.indeterminate = checkedRows.length > 0 && checkedRows.length < fileRows.length;
    }
    if (fileMulti) fileMulti.hidden = checkedRows.length < 2;
    if (multiCount) multiCount.textContent = String(checkedRows.length);
  }

  fileRows.forEach(function (row) {
    var check = row.querySelector(".file-check");
    row.addEventListener("click", function (event) {
      if (event.target === check) return;
      if (event.target.closest("input, button, a")) return;
      check.checked = !check.checked;
      updateFileDetail(row);
      syncFileSelection();
    });
    check.addEventListener("change", function () {
      updateFileDetail(row);
      syncFileSelection();
    });
  });

  if (fileAllCheck) {
    fileAllCheck.addEventListener("change", function () {
      fileRows.forEach(function (row) {
        row.querySelector(".file-check").checked = fileAllCheck.checked;
      });
      syncFileSelection();
    });
  }

  if (fileRows.length) {
    var initiallyChecked = fileRows.filter(function (row) {
      return row.querySelector(".file-check").checked;
    })[0];
    if (initiallyChecked) updateFileDetail(initiallyChecked);
    syncFileSelection();
  }

  /* ---------- Empty, filtered, disconnected and failed states ---------- */

  var fileCrumbs = document.querySelector("#view-files .crumbs");
  var sftpSide = document.getElementById("sftpSide");

  function setViewMeta(name, text) {
    var meta = document.querySelector('[data-meta="' + name + '"]');
    if (meta) meta.textContent = text;
  }

  function updateConnectionIndicator(kind) {
    var status = document.querySelector(".conn-status");
    var titleDot = document.querySelector(".host-title-row .status-dot");
    var railHost = document.querySelector(".host.is-active");
    var railDot = railHost ? railHost.querySelector(".host-dot") : null;
    var railLatency = railHost ? railHost.querySelector(".host-latency") : null;
    if (!status) return;
    status.textContent = "";
    var dot = document.createElement("span");
    dot.className = "status-dot " + (kind === "reconnecting" ? "is-warn" : "is-offline");
    dot.setAttribute("aria-hidden", "true");
    status.appendChild(dot);
    status.appendChild(document.createTextNode(kind === "reconnecting" ? "reconnecting" : "unreachable"));
    if (titleDot) {
      titleDot.classList.remove("is-online", "is-offline", "is-warn");
      titleDot.classList.add(kind === "reconnecting" ? "is-warn" : "is-offline");
    }
    if (railDot) {
      railDot.classList.remove("is-online", "is-warn");
      if (kind === "reconnecting") railDot.classList.add("is-warn");
    }
    if (railLatency) {
      railLatency.textContent = kind === "reconnecting" ? "reconnecting" : "offline";
    }
  }

  function applyState(state) {
    var sessionTabsBar = document.querySelector(".session-tabs");
    var terminalFrame = document.querySelector(".terminal-frame");
    var reconnectBar = document.getElementById("reconnectBar");

    if (state === "empty-servers") {
      showControl("servers");
      var railSection = document.querySelector(".rail-section");
      if (railSection) railSection.hidden = true;
      var serversLayout = document.querySelector(".servers-layout");
      if (serversLayout) serversLayout.hidden = true;
      var serversState = document.querySelector('[data-state-panel="empty-servers"]');
      if (serversState) serversState.hidden = false;
      setViewMeta("servers", "0 hosts · no groups yet");
    } else if (state === "empty-keys") {
      showControl("keys");
      var keysLayout = document.querySelector(".keys-layout");
      if (keysLayout) keysLayout.hidden = true;
      var keysState = document.querySelector('[data-state-panel="empty-keys"]');
      if (keysState) keysState.hidden = false;
      setViewMeta("keys", "0 keys · scoped for the Agent API");
    } else if (state === "empty-audit") {
      showControl("audit");
      var auditPanel = document.querySelector("#view-audit .data-panel");
      if (auditPanel) auditPanel.hidden = true;
      var auditState = document.querySelector('[data-state-panel="empty-audit"]');
      if (auditState) auditState.hidden = false;
      var auditFilters = document.querySelectorAll("#view-audit .filters select");
      if (auditFilters.length > 1) {
        auditFilters[0].value = "Sessions";
        auditFilters[1].value = "Failure";
      }
      setViewMeta("audit", "0 events · Sessions · Failure");
    } else if (state === "empty-sessions") {
      showHost("terminal");
      if (sessionTabsBar) sessionTabsBar.hidden = true;
      if (terminalFrame) terminalFrame.hidden = true;
      var sessionsState = document.querySelector('[data-view-state="empty-sessions"]');
      if (sessionsState) sessionsState.hidden = false;
    } else if (state === "reconnecting") {
      showHost("terminal");
      if (reconnectBar) reconnectBar.hidden = false;
      updateConnectionIndicator("reconnecting");
    } else if (state === "host-unreachable") {
      showHost("terminal");
      if (sessionTabsBar) sessionTabsBar.hidden = true;
      if (terminalFrame) terminalFrame.hidden = true;
      var unreachableState = document.querySelector('[data-view-state="host-unreachable"]');
      if (unreachableState) unreachableState.hidden = false;
      updateConnectionIndicator("unreachable");
    } else if (state === "empty-folder") {
      showHost("files");
      var filesTable = document.querySelector("[data-files-table-scroll]");
      if (filesTable) filesTable.hidden = true;
      var emptyFolder = document.querySelector('[data-files-empty="empty-folder"]');
      if (emptyFolder) emptyFolder.hidden = false;
      var zipButton = document.querySelector("[data-download-zip]");
      if (zipButton) zipButton.hidden = true;
      if (sftpSide) sftpSide.hidden = true;
      if (fileCrumbs && !fileCrumbs.querySelector(".crumb-restore")) {
        var currentCrumb = fileCrumbs.querySelector(".crumb-current");
        if (currentCrumb) {
          currentCrumb.textContent = "restore";
          currentCrumb.classList.add("crumb-restore");
          var backupCrumb = document.createElement("span");
          backupCrumb.textContent = "backups";
          var crumbSep = document.createElement("span");
          crumbSep.className = "crumb-sep";
          crumbSep.textContent = "/";
          currentCrumb.parentNode.insertBefore(backupCrumb, currentCrumb);
          currentCrumb.parentNode.insertBefore(crumbSep, currentCrumb);
        }
      }
    } else if (state === "permission-denied") {
      showHost("files");
      var permissionNotice = document.querySelector('[data-files-notice="permission-denied"]');
      if (permissionNotice) permissionNotice.hidden = false;
      Array.prototype.slice.call(document.querySelectorAll("#view-files [data-files-write]")).forEach(function (control) {
        control.hidden = true;
      });
    }
  }

  var requestedPanel = params.get("panel");
  var requestedDialog = params.get("dialog");
  var requestedState = params.get("state");

  if (requestedPanel === "sessions") {
    setSessionsDrawer(true);
  } else if (requestedPanel === "transfers" || requestedPanel === "file-details") {
    showHost("files");
    setSftpPanel(requestedPanel);
  }

  if (requestedDialog === "close-tab") {
    setCloseTabDialog(true, "main");
  }

  if (requestedState) {
    applyState(requestedState);
  }

  Array.prototype.slice.call(document.querySelectorAll("form")).forEach(function (form) {
    form.addEventListener("submit", function (event) {
      event.preventDefault();
    });
  });
})();
