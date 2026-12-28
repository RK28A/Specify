(async function adblock() {
  if (window.__spicetifyAdblock) return;
  window.__spicetifyAdblock = true;

  const SLOTS_SERVICES = ["spotify.ads.esperanto.slots.proto.Slots", "spotify.ads.esperanto.proto.Slots"];
  const SETTINGS_SERVICES = ["spotify.ads.esperanto.settings.proto.Settings", "spotify.ads.esperanto.proto.Settings"];
  const TESTING_SERVICES = ["spotify.ads.esperanto.testing.proto.Testing", "spotify.ads.esperanto.proto.Testing"];
  const PRODUCT_STATE_KEYS = ["ads", "catalogue", "product", "type"];
  const PRODUCT_STATE_OVERRIDES = { ads: "0", catalogue: "premium", product: "premium", type: "premium" };
  const FEATURE_OVERRIDES = {
    enableEsperantoMigration: true,
    enableInAppMessaging: false,
    hideUpgradeCTA: true,
    enablePremiumUserForMiniPlayer: true,
  };
  const BLOCKED_AD_SERVER = "http://localhost/no/thanks";
  const PLAYTIME_OFFSET = -100000000000;
  const RELOAD_KEY = "spicetify-adblock:reloaded";
  const CALL_TIMEOUT = 5000;
  const SLOT_ROUNDS = 60;
  const HIDDEN_SELECTORS = [
    ".ScclvBC0NsMgQLQC",
    ".Mvhjv8IKLGjQx94MVOgP",
    ".sl_aPp6GDg05ItSfmsS7",
    ".nHCJskDZVlmDhNNS9Ixv",
    ".utUDWsORU96S7boXm2Aq",
    ".cpBP3znf6dhHLA2dywjy",
    ".G7JYBeU1c2QawLyFs5VK",
    ".vYl1kgf1_R18FCmHgdw2",
    ".vZkc6VwrFz0EjVBuHGmx",
    ".iVAZDcTm1XGjxwKlQisz",
    "._I_1HMbDnNlNAaViEnbp",
    ".xXj7eFQ8SoDKYXy6L3E1",
    ".F68SsPm8lZFktQ1lWsQz",
    ".MnW5SczTcbdFHxLZ_Z8j",
    ".WiPggcPDzbwGxoxwLWFf",
    ".ReyA3uE3K7oEz7PTTnAn",
    ".x8e0kqJPS0bM4dVK7ESH",
    ".gZ2Nla3mdRREDCwybK6X",
    ".SChMe0Tert7lmc5jqH01",
    ".AwF4EfqLOIJ2xO7CjHoX",
    ".UlkNeRDFoia4UDWtrOr4",
    ".k_RKSQxa2u5_6KmcOoSw",
    "._mWmycP_WIvMNQdKoAFb",
    ".O3UuqEx6ibrxyOJIdpdg",
    ".akCwgJVf4B4ep6KYwrk5",
    ".bIA4qeTh_LSwQJuVxDzl",
    ".ajr9pah2nj_5cXrAofU_",
    ".gvn0k6QI7Yl_A0u46hKn",
    ".obTnuSx7ZKIIY1_fwJhe",
    ".IiLMLyxs074DwmEH4x5b",
    ".RJjM91y1EBycwhT_wH59",
    ".mxn5B5ceO2ksvMlI1bYz",
    ".l8wtkGVi89_AsA3nXDSR",
    ".Th1XPPdXMnxNCDrYsnwb",
    ".SJMBltbXfqUiByDAkUN_",
    ".Nayn_JfAUsSO0EFapLuY",
    ".YqlFpeC9yMVhGmd84Gdo",
    ".HksuyUyj1n3aTnB4nHLd",
    ".DT8FJnRKoRVWo77CPQbQ",
    "._Cq69xKZBtHaaeMZXIdk",
    ".main-leaderboardComponent-container",
    ".sponsor-container",
    "a.link-subtle.main-navBar-navBarLink.GKnnhbExo0U9l7Jz2rdc",
    ".main-topBar-UpgradeButton",
    '.main-contextMenu-menuItem a[href^="https://www.spotify.com/premium/"]',
    'div[data-testid*="hpto"]',
    "#leaderboard-ad-element",
    "#view-billboard-ad",
    '[data-testid="billboard-minimized"]',
    '[data-testid="billboard-image-link"]',
    '[data-testid="hpto-parent-container"]',
    '[data-testid="hpto-native"]',
    '[data-testid="hpto-image"]',
    '[data-testid="html-hpto-container"]',
    '[data-testid="html-hpto-iframe"]',
    '[data-testid="hpto-native-buttons"]',
    '[data-testid="home-ad-card"]',
    '[data-testid="home-ads-container"]',
    '[data-testid*="home-ad-"]',
    '[data-testid="signup-bar"]',
    "div:has(> .ScclvBC0NsMgQLQC)",
    "div:has(> .main-leaderboardComponent-container)",
  ];

  const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

  const report = (label, error) => console.error(`[adblock] ${label}`, error);

  const limited = async (start) => {
    let timer;
    const expired = new Promise((_, reject) => {
      timer = setTimeout(reject, CALL_TIMEOUT, new Error("Timed out"));
    });
    try {
      return await Promise.race([start(), expired]);
    } finally {
      clearTimeout(timer);
    }
  };

  const attempt = async (label, action) => {
    try {
      return await limited(action);
    } catch (error) {
      report(label, error);
      return undefined;
    }
  };

  const until = async (read, interval = 100, limit = Number.POSITIVE_INFINITY) => {
    const deadline = Date.now() + limit;
    for (;;) {
      let value;
      try {
        value = read();
      } catch {
        value = undefined;
      }
      if (value) return value;
      if (Date.now() >= deadline) return undefined;
      await sleep(interval);
    }
  };

  const readProductState = (platform) =>
    platform?.UserAPI?._product_state || platform?.UserAPI?._product_state_service || platform?.ProductStateAPI?.productStateApi;

  const platform = await until(() => {
    const candidate = window.Spicetify?.Platform;
    if (!candidate?.AdManagers?.audio || typeof candidate.version !== "string") return undefined;
    return readProductState(candidate)?.transport ? candidate : undefined;
  });

  await Promise.race([new Promise((resolve) => window.Spicetify?.Events?.webpackLoaded?.on(resolve)), sleep(5000)]);

  const adManagers = platform.AdManagers;
  const { audio } = adManagers;
  const productState = readProductState(platform);
  const { transport } = productState;
  const version = platform.version.split(".").map((part) => Number.parseInt(part, 10) || 0);
  const usesBigIntIntervals = version[0] > 1 || (version[0] === 1 && (version[1] > 2 || (version[1] === 2 && version[2] >= 82)));

  const valuesOf = (target) => {
    const values = [];
    let keys;
    try {
      keys = Object.keys(target);
    } catch {
      return values;
    }
    for (const key of keys) {
      try {
        values.push(target[key]);
      } catch {
        continue;
      }
    }
    return values;
  };

  const loadModules = async () => {
    const queue = await until(() => window.rspackChunk || window.webpackChunkclient_web || window.rspackChunkclient_web, 50, 10000);
    if (!queue) throw new Error("Could not find the chunk queue");

    let require;
    queue.push([
      [Symbol("adblock")],
      {},
      (runtime) => {
        require = runtime;
      },
    ]);
    await until(() => require, 50, 10000);
    if (!require?.m) throw new Error("Could not reach the module registry");

    const factories = new Set(valuesOf(require.m));
    const cache = [];
    const functions = [];
    for (const id of Object.keys(require.m)) {
      let exported;
      try {
        exported = require(id);
      } catch {
        continue;
      }
      cache.push(exported);
      if (!exported || typeof exported !== "object") continue;
      for (const value of valuesOf(exported)) {
        if (typeof value === "function") {
          functions.push(value);
        } else if (value && typeof value === "object") {
          for (const nested of valuesOf(value)) {
            if (typeof nested === "function" && !factories.has(nested)) functions.push(nested);
          }
        }
      }
    }
    return { cache, functions };
  };

  const findService = (functions, names) =>
    functions.find((candidate) => {
      try {
        return names.includes(candidate.SERVICE_ID);
      } catch {
        return false;
      }
    });

  const createClient = (label, functions, names) => {
    try {
      const Service = findService(functions, names);
      return Service ? new Service(transport) : null;
    } catch (error) {
      report(`Could not create the ${label} client`, error);
      return null;
    }
  };

  const clients = { slots: null, settings: null, testing: null, scanned: false };

  const loadClients = async () => {
    let modules;
    try {
      modules = await loadModules();
    } catch (error) {
      report("Could not load the modules", error);
      return;
    }
    clients.scanned = true;
    clients.slots ??= createClient("slots", modules.functions, SLOTS_SERVICES);
    clients.testing ??= createClient("testing", modules.functions, TESTING_SERVICES);
    clients.settings ??=
      modules.cache.find((exported) => {
        try {
          return exported?.settingsClient;
        } catch {
          return false;
        }
      })?.settingsClient ?? createClient("settings", modules.functions, SETTINGS_SERVICES);
  };

  const slotIdOf = (slot) => slot?.slotId || slot?.slot_id;

  const disableManager = async (manager) => {
    if (typeof manager?.disable === "function") await manager.disable();
  };

  const disableAds = () => attempt("Could not override the product state", () => productState.putOverridesValues({ pairs: PRODUCT_STATE_OVERRIDES }));

  const configureAdManagers = async () => {
    const { billboard, embeddedAd, inStreamApi, leaderboard, sponsoredPlaylist, vto } = adManagers;

    setTimeout(disableAds, 100);

    return Promise.all([
      attempt("Could not move the ad playtime", async () => {
        if (clients.testing) await clients.testing.addPlaytime({ seconds: PLAYTIME_OFFSET });
        else if (clients.scanned) await window.Spicetify?.CosmosAsync?.post("sp://ads/v1/testing/playtime", { value: PLAYTIME_OFFSET });
      }),
      attempt("Could not disable the audio ads", async () => {
        await disableManager(audio);
        audio.isNewAdsNpvEnabled = false;
      }),
      attempt("Could not disable the billboard ads", () => disableManager(billboard)),
      attempt("Could not disable the leaderboard ads", async () => {
        if (typeof leaderboard?.disableLeaderboard === "function") await leaderboard.disableLeaderboard();
      }),
      attempt("Could not disable the sponsored playlists", () => disableManager(sponsoredPlaylist)),
      attempt("Could not disable the in-stream ads", () => disableManager(inStreamApi)),
      attempt("Could not disable the video ads", async () => {
        if (!vto) return;
        await disableManager(vto.manager);
        vto.isNewAdsNpvEnabled = false;
      }),
      attempt("Could not disable the embedded ads", () => disableManager(embeddedAd?.embeddedAdManager)),
    ]);
  };

  const updateInterval = async (update, slotId) => {
    const preferred = usesBigIntIntervals ? 0n : "0";
    const fallback = usesBigIntIntervals ? "0" : 0n;
    try {
      await update({ slotId, timeInterval: preferred });
    } catch {
      await update({ slotId, timeInterval: fallback });
    }
  };

  const updateSlotSettings = async (slotId) => {
    const settings = clients.settings;
    if (!settings || !slotId) return;
    await attempt("Could not override the ad server", () => settings.updateAdServerEndpoint({ slotIds: [slotId], url: BLOCKED_AD_SERVER }));
    await attempt("Could not reset the stream interval", () => updateInterval((request) => settings.updateStreamTimeInterval(request), slotId));
    await attempt("Could not disable the slot", () => settings.updateSlotEnabled({ slotId, enabled: false }));
    await attempt("Could not reset the display interval", () => updateInterval((request) => settings.updateDisplayTimeInterval(request), slotId));
  };

  const handleAdSlot = (data) => {
    const slotId = data?.adSlotEvent?.slotId;
    if (slotId) {
      const connector = audio?.inStreamApi?.adsCoreConnector;
      attempt("Could not clear the slot", async () => {
        if (typeof connector?.clearSlot === "function") await connector.clearSlot(slotId);
      });
      attempt("Could not clear the slot ads", async () => {
        if (clients.slots) await clients.slots.clearAllAds({ slotId });
      });
      updateSlotSettings(slotId);
    }
    configureAdManagers();
  };

  const subscribedSlots = new Set();

  const bindToSlot = (slotId) => {
    if (!slotId || subscribedSlots.has(slotId)) return;
    try {
      audio.inStreamApi.adsCoreConnector.subscribeToSlot(slotId, handleAdSlot);
      subscribedSlots.add(slotId);
    } catch (error) {
      report("Could not subscribe to the slot", error);
    }
    setTimeout(handleAdSlot, 50, { adSlotEvent: { slotId } });
  };

  const fetchSlots = async () => {
    if (clients.slots) return (await clients.slots.getSlots()).adSlots;
    return window.Spicetify.CosmosAsync.get("sp://ads/v1/slots");
  };

  let slots = [];

  const refreshSlots = async () => {
    const found = await limited(fetchSlots);
    if (!Array.isArray(found)) throw new Error("Unexpected slot list");
    slots = found;
    for (const slot of slots) bindToSlot(slotIdOf(slot));
  };

  const bindToSlots = async () => {
    for (let round = 0; round < SLOT_ROUNDS; round++) {
      if (!clients.slots || !clients.settings || !clients.testing) await loadClients();
      try {
        await refreshSlots();
        return;
      } catch (error) {
        if (round % 20 === 0) report("Could not list the ad slots, retrying", error);
      }
      await sleep(Math.min(1000 * (round + 1), 10000));
    }
    report("Could not list the ad slots", new Error("Gave up"));
  };

  const escapeForSelector = (text) => text.replace(/["\\]/g, "\\$&").replace(/[\n\r\f]/g, " ");

  const hideAdLikeElements = () => {
    let style = document.querySelector("style.spicetify-adblock");
    if (!style) {
      style = document.createElement("style");
      style.className = "spicetify-adblock";
      document.head.appendChild(style);
    }
    let rules = `${HIDDEN_SELECTORS.join(", ")} {display: none !important;} .main-home-homeHeader {height: 256px !important;}`;
    let upgradeText;
    try {
      upgradeText = window.Spicetify?.Locale?.get("upgrade.tooltip.title");
    } catch {
      upgradeText = undefined;
    }
    if (typeof upgradeText === "string" && upgradeText) {
      const escaped = escapeForSelector(upgradeText);
      rules += ` button[title="${escaped}"], button[aria-label="${escaped}"] {display: none !important;}`;
    }
    if (style.textContent !== rules) style.textContent = rules;
  };

  const readSessionFlag = (key) => {
    try {
      return sessionStorage.getItem(key) !== null;
    } catch {
      return true;
    }
  };

  const writeSessionFlag = (key) => {
    try {
      sessionStorage.setItem(key, "1");
    } catch {
      return;
    }
  };

  const effectsAllowed = !readSessionFlag(RELOAD_KEY);

  const storeFeatureOverrides = () => {
    try {
      const stored = JSON.parse(localStorage.getItem("spicetify-exp-features") || "{}");
      if (!stored || typeof stored !== "object") return;
      for (const [name, value] of Object.entries(FEATURE_OVERRIDES)) {
        if (typeof stored[name]?.value !== "undefined") stored[name].value = value;
      }
      localStorage.setItem("spicetify-exp-features", JSON.stringify(stored));
    } catch (error) {
      report("Could not store the feature overrides", error);
    }
  };

  const enableExperimentalFeatures = async () => {
    storeFeatureOverrides();

    const remoteConfig = platform.RemoteConfigDebugAPI;
    if (typeof remoteConfig?.getProperties === "function" && typeof remoteConfig.setOverride === "function") {
      const properties = await remoteConfig.getProperties();
      if (!Array.isArray(properties)) return;
      for (const [name, value] of Object.entries(FEATURE_OVERRIDES)) {
        const ref = properties.find((property) => property?.source === "web" && property?.type === "boolean" && property?.name === name);
        if (!ref) continue;
        const runEffects = effectsAllowed && ref.localValue !== value;
        if (runEffects) writeSessionFlag(RELOAD_KEY);
        await attempt(`Could not override ${name}`, () => remoteConfig.setOverride({ ref, value }, { autoRunOverrideEffects: runEffects }));
      }
    } else if (typeof remoteConfig?.setOverride === "function") {
      for (const [name, value] of Object.entries(FEATURE_OVERRIDES)) {
        await attempt(`Could not override ${name}`, () => remoteConfig.setOverride({ source: "web", type: "boolean", name }, value));
      }
    } else if (window.Spicetify?.RemoteConfigResolver && typeof window.Spicetify.createInternalMap === "function") {
      window.Spicetify.RemoteConfigResolver.value.setOverrides(window.Spicetify.createInternalMap(FEATURE_OVERRIDES));
    }
  };

  attempt("Could not hide the ad elements", async () => hideAdLikeElements());
  attempt("Could not watch the product state", async () => productState.subValues({ keys: PRODUCT_STATE_KEYS }, () => configureAdManagers()));
  disableAds();

  await loadClients();

  configureAdManagers();
  attempt("Could not set the feature overrides", enableExperimentalFeatures);
  bindToSlots().catch((error) => report("Could not bind to the ad slots", error));

  setTimeout(() => {
    attempt("Could not hide the ad elements", async () => hideAdLikeElements());
    attempt("Could not set the feature overrides", enableExperimentalFeatures);
  }, 3000);
  setTimeout(async () => {
    if (clients.slots) await attempt("Could not refresh the ad slots", refreshSlots);
    for (const slot of slots) updateSlotSettings(slotIdOf(slot));
  }, 5000);
})();
