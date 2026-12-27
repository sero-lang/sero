import * as vscode from "vscode";
import {
  LanguageClient,
  LanguageClientOptions,
  ServerOptions,
} from "vscode-languageclient/node";
import {
  binarySupportsLsp,
  downloadAndVerifyRelease,
  mapPlatformArch,
  resolveLocalBinaryDetailed,
} from "./binary";

let client: LanguageClient | undefined;
let outputChannel: vscode.OutputChannel | undefined;

export async function activate(context: vscode.ExtensionContext): Promise<void> {
  outputChannel = vscode.window.createOutputChannel("Sero Language Server");
  context.subscriptions.push(outputChannel);

  context.subscriptions.push(
    vscode.commands.registerCommand("sero.restartServer", async () => {
      await stopClient();
      await startClient(context, true);
    })
  );

  context.subscriptions.push(
    vscode.commands.registerCommand("sero.downloadBinary", async () => {
      const downloaded = await runDownloadWithProgress(context);
      if (downloaded) {
        await stopClient();
        await startClient(context, false, downloaded);
      }
    })
  );

  context.subscriptions.push(
    vscode.workspace.onDidChangeConfiguration(async (e) => {
      if (
        e.affectsConfiguration("sero.server.path") ||
        e.affectsConfiguration("sero.server.extraArgs")
      ) {
        await stopClient();
        await startClient(context, false);
      }
    })
  );

  await startClient(context, true);
}

export async function deactivate(): Promise<void> {
  await stopClient();
}

async function stopClient(): Promise<void> {
  if (client) {
    const active = client;
    client = undefined;
    try {
      await active.stop();
    } catch {
      // Ignore shutdown errors when process already exited.
    }
  }
}

async function startClient(
  context: vscode.ExtensionContext,
  promptDownloadIfMissing: boolean,
  overrideBinaryPath?: string
): Promise<void> {
  const cfg = vscode.workspace.getConfiguration("sero");
  const configuredPath = cfg.get<string>("server.path", "");
  const extraArgs = cfg.get<string[]>("server.extraArgs", []);
  const repo = cfg.get<string>("release.repo", "sero-lang/sero");
  const workspaceDirs = (vscode.workspace.workspaceFolders ?? []).map(
    (f) => f.uri.fsPath
  );

  let binaryPath: string | null = overrideBinaryPath ?? null;
  let incompatiblePath: string | null = null;
  let fromConfiguredPath = false;

  if (!binaryPath) {
    const resolved = resolveLocalBinaryDetailed({
      configuredPath,
      workspaceDirs,
      globalStorageDir: context.globalStorageUri.fsPath,
    });
    binaryPath = resolved.binaryPath;
    incompatiblePath = resolved.incompatiblePath;
    fromConfiguredPath = resolved.fromConfiguredPath;
  }

  if (incompatiblePath && binaryPath) {
    outputChannel?.appendLine(
      `Skipped incompatible Sero binary at ${incompatiblePath} (does not support 'sero lsp'); using ${binaryPath}.`
    );
  }

  if (!binaryPath && fromConfiguredPath) {
    const message = incompatiblePath
      ? `Configured sero.server.path (${incompatiblePath}) does not support 'sero lsp' (outdated Sero binary). Update it or clear sero.server.path to auto-download.`
      : `Configured sero.server.path (${configuredPath}) does not exist or is not executable.`;
    outputChannel?.appendLine(message);
    const choice = await vscode.window.showErrorMessage(message, "Configure Path");
    if (choice === "Configure Path") {
      void vscode.commands.executeCommand(
        "workbench.action.openSettings",
        "sero.server.path"
      );
    }
    return;
  }

  if (!binaryPath && promptDownloadIfMissing) {
    const reason = incompatiblePath
      ? `Found Sero binary at ${incompatiblePath}, but it does not support 'sero lsp' (outdated version).`
      : "Sero binary not found.";
    if (incompatiblePath) {
      outputChannel?.appendLine(reason);
    }

    if (!mapPlatformArch()) {
      const choice = await vscode.window.showWarningMessage(
        `${reason} Prebuilt releases are currently available only for Linux/macOS. Build from source with 'go build -o sero main.go' and set sero.server.path.`,
        "Configure Path"
      );
      if (choice === "Configure Path") {
        void vscode.commands.executeCommand(
          "workbench.action.openSettings",
          "sero.server.path"
        );
      }
      return;
    }

    const promptFn = incompatiblePath
      ? vscode.window.showWarningMessage
      : vscode.window.showInformationMessage;
    const choice = await promptFn(
      `${reason} Download latest release from GitHub (${repo})?`,
      "Download",
      "Configure Path",
      "Dismiss"
    );
    if (choice === "Download") {
      binaryPath = await runDownloadWithProgress(context);
    } else if (choice === "Configure Path") {
      void vscode.commands.executeCommand(
        "workbench.action.openSettings",
        "sero.server.path"
      );
      return;
    } else {
      return;
    }
  }

  if (!binaryPath) {
    return;
  }

  outputChannel?.appendLine(`Starting Sero LSP: ${binaryPath} lsp --stdio ${extraArgs.join(" ")}`);

  const serverOptions: ServerOptions = {
    command: binaryPath,
    args: ["lsp", "--stdio", ...extraArgs],
    options: {
      env: process.env,
    },
  };

  const clientOptions: LanguageClientOptions = {
    documentSelector: [
      { scheme: "file", language: "sero" },
      { scheme: "file", language: "xdn" },
    ],
    synchronize: {
      fileEvents: [
        vscode.workspace.createFileSystemWatcher("**/*.sr"),
        vscode.workspace.createFileSystemWatcher("**/pkg.xdn"),
        vscode.workspace.createFileSystemWatcher("**/pkg.lock.xdn"),
      ],
    },
    outputChannel,
  };

  client = new LanguageClient(
    "sero",
    "Sero Language Server",
    serverOptions,
    clientOptions
  );

  try {
    await client.start();
  } catch (err) {
    const msg = err instanceof Error ? err.message : String(err);
    outputChannel?.appendLine(`Failed to start Sero LSP (${binaryPath}): ${msg}`);
    client = undefined;
    const actions = mapPlatformArch()
      ? ["Download Latest", "Configure Path", "Show Output"]
      : ["Configure Path", "Show Output"];
    const choice = await vscode.window.showErrorMessage(
      `Failed to start Sero Language Server (${binaryPath}): ${msg}`,
      ...actions
    );
    if (choice === "Download Latest") {
      const downloaded = await runDownloadWithProgress(context);
      if (downloaded) {
        await startClient(context, false, downloaded);
      }
    } else if (choice === "Configure Path") {
      void vscode.commands.executeCommand(
        "workbench.action.openSettings",
        "sero.server.path"
      );
    } else if (choice === "Show Output") {
      outputChannel?.show(true);
    }
  }
}

async function runDownloadWithProgress(
  context: vscode.ExtensionContext
): Promise<string | null> {
  const cfg = vscode.workspace.getConfiguration("sero");
  const repo = cfg.get<string>("release.repo", "sero-lang/sero");
  const includePrerelease = cfg.get<boolean>("release.includePrerelease", true);

  try {
    const result = await vscode.window.withProgress(
      {
        location: vscode.ProgressLocation.Notification,
        title: `Downloading Sero from GitHub (${repo})...`,
        cancellable: false,
      },
      async () => {
        return downloadAndVerifyRelease({
          repo,
          includePrerelease,
          globalStorageDir: context.globalStorageUri.fsPath,
        });
      }
    );
    if (!binarySupportsLsp(result.binaryPath)) {
      outputChannel?.appendLine(
        `Downloaded Sero ${result.tag} (${result.binaryPath}), but it does not support 'sero lsp'.`
      );
      const choice = await vscode.window.showWarningMessage(
        `Downloaded Sero ${result.tag}, but that release does not support 'sero lsp' yet. Build from source with 'go build -o sero main.go' and set sero.server.path.`,
        "Configure Path"
      );
      if (choice === "Configure Path") {
        void vscode.commands.executeCommand(
          "workbench.action.openSettings",
          "sero.server.path"
        );
      }
      return null;
    }
    void vscode.window.showInformationMessage(
      `Installed Sero ${result.tag} at ${result.binaryPath}`
    );
    return result.binaryPath;
  } catch (err) {
    const msg = err instanceof Error ? err.message : String(err);
    outputChannel?.appendLine(`Download failed: ${msg}`);
    void vscode.window.showErrorMessage(`Failed to download Sero: ${msg}`);
    return null;
  }
}
