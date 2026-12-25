(function () {
  "use strict";

  var VIEWS = [
    {
      id: "campaign",
      num: "01",
      title: "01 — Multi-Post Campaign Workspace",
      shortTitle: "Multi-Post Campaign Workspace",
      src: "assets/plates/workbench-screenshot.png?v=discoursa",
      fullSrc: "assets/screenshots/01-campaign-workspace.jpg?v=discoursa",
      alt: "Discoursa desktop application showing multi-post campaign workspace, 1,000 comments KPI strip, Campaign Comparison table, and filter chips",
      caption:
        "Queue multiple Reels or posts, monitor tabular KPIs (1,000 comments, 899 unique users in 109.3s), compare per-post questions and noise ratios, and open styled Excel workbooks in one click."
    },
    {
      id: "intent",
      num: "02",
      title: "02 — Buying Intent & Row Triage",
      shortTitle: "Buying Intent & Row Triage",
      src: "assets/screenshots/02-buying-intent-triage.jpg?v=discoursa",
      fullSrc: "assets/screenshots/02-buying-intent-triage.jpg?v=discoursa",
      alt: "Buying Intent filter view isolating 68 purchase-intent comments with amber INTENT badges and inline triage controls",
      caption:
        "Filter straight to Buying Intent leads with amber INTENT tags, triage status selectors, star bookmarks, per-row notes, and instant one-click quote copy."
    },
    {
      id: "velocity",
      num: "03",
      title: "03 — Engagement Velocity & Keyword Insights",
      shortTitle: "Engagement Velocity & Keyword Insights",
      src: "assets/screenshots/03-campaign-insights-velocity.jpg?v=discoursa",
      fullSrc: "assets/screenshots/03-campaign-insights-velocity.jpg?v=discoursa",
      alt: "Campaign Insights drawer displaying Engagement Velocity bar chart, Top Keywords, Hashtags and Mentions, and Top Commenters",
      caption:
        "Click any bar in the Engagement Velocity timeline to scope the sheet to a date window, inspect top keywords and @mentions, track unanswered brand replies, and export Quote Cards."
    },
    {
      id: "acp",
      num: "04",
      title: "04 — 1-Click Local AI via ACP (No API Key)",
      shortTitle: "1-Click Local AI via ACP",
      src: "assets/screenshots/04-ai-acp-connect.jpg?v=discoursa",
      fullSrc: "assets/screenshots/04-ai-acp-connect.jpg?v=discoursa",
      alt: "AI Comment Insights modal showing Antigravity Connected via ACP, OpenCode, Kiro, stratified sample budget, and handle anonymization toggle",
      caption:
        "Auto-detect installed ACP agents (Antigravity, OpenCode, Kiro, Command Code) with zero API keys, pick a stratified comment budget, and anonymize @handles before sending to any LLM."
    },
    {
      id: "sentiment",
      num: "05",
      title: "05 — Macro Sentiment, Granular Emotions & ABSA",
      shortTitle: "Macro Sentiment, Granular Emotions & ABSA",
      src: "assets/screenshots/05-ai-sentiment-absa.png?v=discoursa",
      fullSrc: "assets/screenshots/05-ai-sentiment-absa.png?v=discoursa",
      alt: "AI Insights Report comparing raw volume vs like-weighted sentiment, 11 granular emotions and intents bars, and Aspect-Based Drivers",
      caption:
        "Compare unweighted comment volume against like-weighted agreement (31% vs. 51% positive), click any granular emotion bar to filter comments, and inspect Aspect-Based Drivers."
    },
    {
      id: "risk",
      num: "06",
      title: "06 — Executive Summary & PR / Risk Escalations",
      shortTitle: "Executive Summary & PR / Risk Escalations",
      src: "assets/screenshots/06-ai-executive-risk-summary.jpg?v=discoursa",
      fullSrc: "assets/screenshots/06-ai-executive-risk-summary.jpg?v=discoursa",
      alt: "AI Insights Report showing PR and Risk Escalations Detected alert box, Executive Summary, and Export Report Bundle button",
      caption:
        "Catch scam solicitations, privacy accusations, and unanswered high-like questions automatically alongside a 5-part Executive Summary and one-click .xlsx + .md + .json bundle export."
    }
  ];

  var activeViewIndex = 0;
  var lightboxIndex = 0;

  var wbTabs = Array.prototype.slice.call(document.querySelectorAll(".wb-tab"));
  var contactThumbs = Array.prototype.slice.call(document.querySelectorAll(".contact-thumb"));
  var wbImg = document.getElementById("workbenchImage");
  var wbPanel = document.getElementById("workbenchPanel");
  var wbTitle = document.getElementById("workbenchTitle");
  var wbCaption = document.getElementById("workbenchCaption");
  var prevViewBtn = document.getElementById("prevViewBtn");
  var nextViewBtn = document.getElementById("nextViewBtn");
  var expandViewBtn = document.getElementById("expandViewBtn");

  function setWorkbenchView(index) {
    var nextIdx = (index + VIEWS.length) % VIEWS.length;
    activeViewIndex = nextIdx;
    var view = VIEWS[nextIdx];

    wbTabs.forEach(function (tab, i) {
      var selected = i === nextIdx;
      tab.classList.toggle("is-active", selected);
      tab.setAttribute("aria-selected", selected ? "true" : "false");
    });

    contactThumbs.forEach(function (thumb, i) {
      thumb.classList.toggle("is-active", i === nextIdx);
    });

    if (wbPanel) {
      wbPanel.setAttribute("aria-labelledby", "tab-" + view.id);
    }

    if (wbImg && wbImg.getAttribute("src") !== view.src) {
      wbImg.classList.add("is-switching");
      wbImg.src = view.src;
      wbImg.alt = view.alt;
      window.setTimeout(function () {
        wbImg.classList.remove("is-switching");
      }, 150);
    }

    if (wbTitle) wbTitle.textContent = view.title;
    if (wbCaption) wbCaption.textContent = view.caption;
  }

  wbTabs.forEach(function (tab, idx) {
    tab.addEventListener("click", function () {
      setWorkbenchView(idx);
    });
    tab.addEventListener("keydown", function (event) {
      if (event.key === "ArrowRight") {
        event.preventDefault();
        var next = (idx + 1) % wbTabs.length;
        setWorkbenchView(next);
        wbTabs[next].focus();
      } else if (event.key === "ArrowLeft") {
        event.preventDefault();
        var prev = (idx - 1 + wbTabs.length) % wbTabs.length;
        setWorkbenchView(prev);
        wbTabs[prev].focus();
      }
    });
  });

  contactThumbs.forEach(function (thumb, idx) {
    thumb.addEventListener("click", function () {
      setWorkbenchView(idx);
    });
  });

  if (prevViewBtn) {
    prevViewBtn.addEventListener("click", function () {
      setWorkbenchView(activeViewIndex - 1);
    });
  }

  if (nextViewBtn) {
    nextViewBtn.addEventListener("click", function () {
      setWorkbenchView(activeViewIndex + 1);
    });
  }

  /* Lightbox Viewer */
  var lightbox = document.getElementById("lightbox");
  var lightboxImg = document.getElementById("lightboxImg");
  var lightboxIndexEl = document.getElementById("lightboxIndex");
  var lightboxTitleEl = document.getElementById("lightboxTitle");
  var lightboxCaptionEl = document.getElementById("lightboxCaption");
  var lightboxPrev = document.getElementById("lightboxPrev");
  var lightboxNext = document.getElementById("lightboxNext");
  var lightboxClose = document.getElementById("lightboxClose");
  var lastFocusedEl = null;

  function renderLightbox(idx) {
    lightboxIndex = (idx + VIEWS.length) % VIEWS.length;
    var item = VIEWS[lightboxIndex];
    if (lightboxImg) {
      lightboxImg.src = item.fullSrc;
      lightboxImg.alt = item.alt;
    }
    if (lightboxIndexEl) lightboxIndexEl.textContent = item.num + " / 06";
    if (lightboxTitleEl) lightboxTitleEl.textContent = item.shortTitle;
    if (lightboxCaptionEl) lightboxCaptionEl.textContent = item.caption;
  }

  function openLightbox(idx) {
    if (!lightbox) return;
    lastFocusedEl = document.activeElement;
    renderLightbox(idx);
    lightbox.hidden = false;
    document.body.style.overflow = "hidden";
    if (lightboxClose) lightboxClose.focus();
  }

  function closeLightbox() {
    if (!lightbox || lightbox.hidden) return;
    lightbox.hidden = true;
    document.body.style.overflow = "";
    if (lastFocusedEl && typeof lastFocusedEl.focus === "function") {
      lastFocusedEl.focus();
    }
  }

  if (expandViewBtn) {
    expandViewBtn.addEventListener("click", function () {
      openLightbox(activeViewIndex);
    });
  }

  if (wbPanel) {
    wbPanel.addEventListener("click", function () {
      openLightbox(activeViewIndex);
    });
  }

  document.querySelectorAll("[data-lightbox-index]").forEach(function (btn) {
    btn.addEventListener("click", function () {
      var idx = parseInt(btn.getAttribute("data-lightbox-index"), 10);
      if (!isNaN(idx)) openLightbox(idx);
    });
  });

  if (lightboxPrev) {
    lightboxPrev.addEventListener("click", function () {
      renderLightbox(lightboxIndex - 1);
    });
  }

  if (lightboxNext) {
    lightboxNext.addEventListener("click", function () {
      renderLightbox(lightboxIndex + 1);
    });
  }

  if (lightboxClose) {
    lightboxClose.addEventListener("click", closeLightbox);
  }

  if (lightbox) {
    lightbox.addEventListener("click", function (event) {
      if (event.target === lightbox) closeLightbox();
    });
  }

  document.addEventListener("keydown", function (event) {
    if (!lightbox || lightbox.hidden) return;
    if (event.key === "Escape") closeLightbox();
    if (event.key === "ArrowLeft") renderLightbox(lightboxIndex - 1);
    if (event.key === "ArrowRight") renderLightbox(lightboxIndex + 1);
  });

  /* Theme Switcher (matches Studio Signal Grid Light & Carbon Matte Dark) */
  var themeToggle = document.getElementById("themeToggle");
  var mobileThemeToggle = document.getElementById("mobileThemeToggle");

  function syncThemeAria() {
    var isDark = document.documentElement.getAttribute("data-theme") === "dark";
    if (themeToggle) themeToggle.setAttribute("aria-pressed", isDark ? "true" : "false");
    if (mobileThemeToggle) mobileThemeToggle.setAttribute("aria-pressed", isDark ? "true" : "false");
  }

  function toggleTheme() {
    var root = document.documentElement;
    var next = root.getAttribute("data-theme") === "dark" ? "light" : "dark";
    root.setAttribute("data-theme", next);
    syncThemeAria();
    try {
      localStorage.setItem("ig-scraper-site-theme", next);
    } catch (e) {}
  }

  syncThemeAria();
  if (themeToggle) themeToggle.addEventListener("click", toggleTheme);
  if (mobileThemeToggle) mobileThemeToggle.addEventListener("click", toggleTheme);

  /* Mobile Drawer */
  var mobileMenuBtn = document.getElementById("mobileMenuBtn");
  var mobileDrawer = document.getElementById("mobileDrawer");
  if (mobileMenuBtn && mobileDrawer) {
    mobileMenuBtn.addEventListener("click", function () {
      var willOpen = mobileDrawer.hidden;
      mobileDrawer.hidden = !willOpen;
      mobileMenuBtn.setAttribute("aria-expanded", willOpen ? "true" : "false");
    });
    mobileDrawer.querySelectorAll("a").forEach(function (link) {
      link.addEventListener("click", function () {
        mobileDrawer.hidden = true;
        mobileMenuBtn.setAttribute("aria-expanded", "false");
      });
    });
  }

  /* CLI & Skill Tabs */
  var codeTabs = Array.prototype.slice.call(document.querySelectorAll(".code-tab"));
  var codePanels = Array.prototype.slice.call(document.querySelectorAll(".code-panel"));
  codeTabs.forEach(function (tab) {
    tab.addEventListener("click", function () {
      var target = tab.getAttribute("data-code-tab");
      codeTabs.forEach(function (t) {
        var active = t === tab;
        t.classList.toggle("is-active", active);
        t.setAttribute("aria-selected", active ? "true" : "false");
      });
      codePanels.forEach(function (panel) {
        var match = panel.getAttribute("data-code-panel") === target;
        panel.classList.toggle("is-active", match);
        panel.hidden = !match;
      });
    });
  });

  /* Copy Buttons with 1400ms Emerald Confirmation */
  function copyText(text, trigger) {
    function showFeedback() {
      trigger.classList.add("is-copied");
      var toast = trigger.querySelector(".copy-toast");
      var originalText = toast ? "" : trigger.textContent;
      if (toast) {
        toast.textContent = "Copied";
      } else {
        trigger.textContent = "Copied";
      }
      window.setTimeout(function () {
        trigger.classList.remove("is-copied");
        if (toast) {
          toast.textContent = "";
        } else {
          trigger.textContent = originalText;
        }
      }, 1400);
    }

    if (navigator.clipboard && navigator.clipboard.writeText) {
      navigator.clipboard.writeText(text).then(showFeedback).catch(showFeedback);
    } else {
      var area = document.createElement("textarea");
      area.value = text;
      area.style.position = "fixed";
      area.style.opacity = "0";
      document.body.appendChild(area);
      area.select();
      try {
        document.execCommand("copy");
      } catch (e) {}
      document.body.removeChild(area);
      showFeedback();
    }
  }

  document.querySelectorAll("[data-copy]").forEach(function (btn) {
    btn.addEventListener("click", function () {
      var payload = btn.getAttribute("data-copy");
      if (payload) copyText(payload, btn);
    });
  });

  /* Product Film Chapter Controls */
  var introVideo = document.getElementById("introVideoPlayer");
  var chapterBtns = Array.prototype.slice.call(document.querySelectorAll(".chapter-btn"));

  function updateActiveChapter(timeSec) {
    var activeBtn = null;
    chapterBtns.forEach(function (btn) {
      var seek = Number(btn.getAttribute("data-seek") || 0);
      if (timeSec >= seek) activeBtn = btn;
    });
    chapterBtns.forEach(function (btn) {
      btn.classList.toggle("is-active", btn === activeBtn);
    });
  }

  if (introVideo && chapterBtns.length) {
    chapterBtns.forEach(function (btn) {
      btn.addEventListener("click", function () {
        var targetTime = Number(btn.getAttribute("data-seek") || 0);
        introVideo.currentTime = targetTime;
        updateActiveChapter(targetTime);
        var playPromise = introVideo.play();
        if (playPromise && typeof playPromise.catch === "function") {
          playPromise.catch(function () {});
        }
      });
    });
    introVideo.addEventListener("timeupdate", function () {
      updateActiveChapter(introVideo.currentTime);
    });
  }

  /* Scroll-Synced Left Command Rail */
  var railLinks = Array.prototype.slice.call(document.querySelectorAll(".rail-link"));
  var observedSections = Array.prototype.slice.call(document.querySelectorAll("[data-observe]"));

  function setActiveRail(sectionId) {
    railLinks.forEach(function (link) {
      link.classList.toggle("is-active", link.getAttribute("data-section") === sectionId);
    });
  }

  if ("IntersectionObserver" in window && observedSections.length) {
    var observer = new IntersectionObserver(
      function (entries) {
        entries.forEach(function (entry) {
          if (entry.isIntersecting) {
            var id = entry.target.getAttribute("data-observe");
            if (id) setActiveRail(id);
          }
        });
      },
      { rootMargin: "-20% 0px -65% 0px", threshold: 0 }
    );
    observedSections.forEach(function (sec) {
      observer.observe(sec);
    });
  }
})();
