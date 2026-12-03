// discord-mygo-music: Discord Rich Presence plugin for MyGo Music
// The bridge is one Go binary, built per platform: bin/dcmygom.exe on Windows,
// bin/dcmygom elsewhere. It reads what MyGo plays and keeps a Discord activity
// in step over Discord's local IPC.

const t = (typeof host !== "undefined" && host.t) ? host.t : (str) => str;
const DEFAULT_CLIENT_ID = "631447533323026432";

let bridgeProcess = null;
let lastSpawnError = null;
let activeBridgePath = null;
const bridgeLogs = [];

function addLog(msg) {
  const ts = new Date().toLocaleTimeString();
  const entry = `[${ts}] ${msg}`;
  bridgeLogs.unshift(entry);
  if (bridgeLogs.length > 60) bridgeLogs.pop();
  console.log(`[discord-mygo-music] ${msg}`);
}

function getPlatform() {
  return (typeof host !== "undefined" && host.platform) ? host.platform : "windows";
}

// Only the extension follows the platform: a program on Windows is an .exe,
// and a program elsewhere is not.
function bridgeFileName() {
  return getPlatform() === "windows" ? "dcmygom.exe" : "dcmygom";
}

function bridgePath() {
  return `bin/${bridgeFileName()}`;
}

function getNativeConfig() {
  const platform = getPlatform();

  if (platform === "windows") {
    return {
      name: "Go Native Engine",
      runtimeInfo: "Go binary (Win32 named pipe, MyGo session queue)",
      makeArgs: (clientId, isDebug) => [clientId, ...(isDebug ? ["-debug"] : [])]
    };
  }

  if (platform === "darwin") {
    return {
      name: "Go Native Engine",
      runtimeInfo: "Go binary (Unix domain socket, MyGo session queue)",
      makeArgs: (clientId, isDebug) => [clientId, ...(isDebug ? ["-debug"] : [])]
    };
  }

  return {
    name: "Go Native Engine",
    runtimeInfo: "Go binary (Unix domain socket, MPRIS2 via playerctl)",
    makeArgs: (clientId, isDebug) => [clientId, ...(isDebug ? ["-debug"] : [])]
  };
}

// The bridge ships in the plugin's own bin folder. A path without a separator
// is looked up on PATH, so the folder is spelled out when the host says where
// the plugin is.
function resolveBridgePath() {
  const dir = (typeof host !== "undefined" && host.dir) ? host.dir : "";
  if (!dir) return bridgePath();
  const sep = dir.includes("\\") ? "\\" : "/";
  return `${dir}${sep}bin${sep}${bridgeFileName()}`;
}

function isDebugEnabled() {
  return Boolean(
    host.setting && (
      host.setting("debugMode") === true ||
      host.setting("debugMode") === "true" ||
      host.setting("debugMode") === "1" ||
      host.setting("debugMode") === 1
    )
  );
}

async function ensureBridge(force = false) {
  if (bridgeProcess && !force) return;

  addLog("Ensuring the Go Discord RPC bridge is active...");
  const cfg = getNativeConfig();
  const clientId = (host.setting && host.setting("discordClientId")) ? host.setting("discordClientId") : DEFAULT_CLIENT_ID;
  const isDebug = isDebugEnabled();
  const binaryPath = resolveBridgePath();

  try {
    addLog(`Spawning ${binaryPath} (Debug: ${isDebug ? "ENABLED" : "DISABLED"})`);
    const proc = host.spawn(binaryPath, cfg.makeArgs(clientId, isDebug));
    bridgeProcess = proc;
    activeBridgePath = binaryPath;
    lastSpawnError = null;
    addLog("Go bridge process started successfully!");

    // Read output stream into log buffer
    (async () => {
      try {
        let line;
        while ((line = await proc.readLine()) !== null) {
          line = line.trim();
          if (line) addLog(line);
        }
      } catch {}
    })();

    proc.wait().then((code) => {
      addLog(`Go bridge process exited with code ${code}.`);
      bridgeProcess = null;
    });
  } catch (err) {
    if (/allowed|permission/i.test(err.message)) {
      lastSpawnError = "Permission Denied: Allow process execution in Settings > Plugins";
    } else {
      lastSpawnError = `${binaryPath}: ${err.message}`;
    }
    addLog(`Spawn failed: ${err.message}`);
  }
}

// Hook called whenever a song is played in MyGo Music
export async function played({ id }) {
  ensureBridge().catch((err) => console.error(`[discord-mygo-music] ${err.message}`));
}

// Home page for status display inside MyGo Music
export async function home() {
  ensureBridge().catch(() => {});
  const cfg = getNativeConfig();
  const clientId = (host.setting && host.setting("discordClientId")) ? host.setting("discordClientId") : DEFAULT_CLIENT_ID;
  const isDebug = Boolean(
    host.setting && (
      host.setting("debugMode") === true ||
      host.setting("debugMode") === "true" ||
      host.setting("debugMode") === "1" ||
      host.setting("debugMode") === 1
    )
  );

  const bridgeStatusText = bridgeProcess
    ? `${t("Active via")} ${cfg.name}`
    : lastSpawnError
    ? `Error: ${lastSpawnError}`
    : t("Starting native bridge engine...");

  return {
    title: t("Discord Status"),
    sections: [
      {
        title: t("Sync Status"),
        tracks: [
          {
            id: "diag-status",
            name: t("Bridge Status"),
            artists: [{ id: "", name: bridgeStatusText }],
            album: { id: "", name: bridgeProcess ? "Running" : "Stopped", imageUrl: "" },
            duration: 0,
          },
          {
            id: "diag-runtime",
            name: t("Engine Architecture"),
            artists: [{ id: "", name: `${cfg.name} (Zero Node/Bun/Deno)` }],
            album: { id: "", name: "100% Native", imageUrl: "" },
            duration: 0,
          },
          {
            id: "diag-client",
            name: t("Discord Client ID"),
            artists: [{ id: "", name: clientId }],
            album: { id: "", name: "RPC App", imageUrl: "" },
            duration: 0,
          },
          {
            id: "diag-debug",
            name: t("Debug Diagnostics"),
            artists: [{ id: "", name: isDebug ? "Enabled (-Debug flag active)" : "Disabled" }],
            album: { id: "", name: isDebug ? "ON" : "OFF", imageUrl: "" },
            duration: 0,
          },
        ],
        albums: [],
        artists: [],
        playlists: [],
      },
    ],
  };
}

// Custom Navigation Page: "debugger"
export async function browse({ page }) {
  if (page === "debugger") {
    if (!bridgeProcess) {
      ensureBridge(true).catch(() => {});
    }

    const cfg = getNativeConfig();
    const clientId = (host.setting && host.setting("discordClientId")) ? host.setting("discordClientId") : DEFAULT_CLIENT_ID;
    const isDebug = Boolean(
      host.setting && (
        host.setting("debugMode") === true ||
        host.setting("debugMode") === "true" ||
        host.setting("debugMode") === "1" ||
        host.setting("debugMode") === 1
      )
    );

    const diagTracks = [
      {
        id: "dbg-runtime",
        name: "Native Platform Engine",
        artists: [{ id: "", name: cfg.runtimeInfo }],
        album: { id: "", name: "NATIVE", imageUrl: "" },
        duration: 0,
      },
      {
        id: "dbg-bridge",
        name: "Bridge Background Process",
        artists: [{ id: "", name: bridgeProcess ? `Running (${bridgePath()})` : `Stopped / ${lastSpawnError || "Not running"}` }],
        album: { id: "", name: bridgeProcess ? "ONLINE" : "OFFLINE", imageUrl: "" },
        duration: 0,
      },
      {
        id: "dbg-path",
        name: "Resolved Script Path",
        artists: [{ id: "", name: activeBridgePath || "Resolving path..." }],
        album: { id: "", name: "Path", imageUrl: "" },
        duration: 0,
      },
      {
        id: "dbg-mode",
        name: "Debug Mode",
        artists: [{ id: "", name: isDebug ? "ENABLED (-Debug flag active, verbose tracing)" : "DISABLED (Enable in Settings > Plugins)" }],
        album: { id: "", name: isDebug ? "ON" : "OFF", imageUrl: "" },
        duration: 0,
      },
      {
        id: "dbg-client",
        name: "Discord Application ID",
        artists: [{ id: "", name: clientId }],
        album: { id: "", name: "Discord", imageUrl: "" },
        duration: 0,
      },
      {
        id: "dbg-permission",
        name: "Process Permission",
        artists: [{ id: "", name: lastSpawnError && /permission|allowed/i.test(lastSpawnError) ? "DENIED: Allow in Settings > Plugins" : "GRANTED (Executable access OK)" }],
        album: { id: "", name: "Security", imageUrl: "" },
        duration: 0,
      },
    ];

    const logTracks = bridgeLogs.length > 0
      ? bridgeLogs.slice(0, 25).map((line, idx) => ({
          id: `dbg-log-${idx}`,
          name: line,
          artists: [{ id: "", name: "Log record" }],
          album: { id: "", name: `#${idx + 1}`, imageUrl: "" },
          duration: 0,
        }))
      : [
          {
            id: "dbg-log-empty",
            name: "No bridge activity logs yet",
            artists: [{ id: "", name: "Play a song in MyGo Music to trigger presence synchronization." }],
            album: { id: "", name: "Empty", imageUrl: "" },
            duration: 0,
          },
        ];

    return {
      title: "Discord Debugger",
      sections: [
        {
          title: "System Status & Diagnostics",
          tracks: diagTracks,
          albums: [],
          artists: [],
          playlists: [],
        },
        {
          title: "Activity Records / Real-Time Logs (Last 25)",
          tracks: logTracks,
          albums: [],
          artists: [],
          playlists: [],
        },
      ],
    };
  }

  return { title: t("no such page"), sections: [] };
}

// Auto start bridge on plugin load
ensureBridge().catch(() => {});
