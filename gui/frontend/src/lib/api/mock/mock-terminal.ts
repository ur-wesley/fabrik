import { numProp, objArg, rawStrProp, strProp } from './helpers';

const SHELL_LABELS: Readonly<Record<string, string>> = {
  pwsh: 'PowerShell 7',
  powershell: 'Windows PowerShell',
  'git-bash': 'Git Bash',
  cmd: 'Command Prompt',
  wsl: 'WSL (Default)',
  bash: 'Bash',
};

export const terminalMockHandlers = {
  TerminalDetectShells: () => [
    {
      id: 'pwsh',
      label: 'PowerShell 7',
      command: 'pwsh',
      args: ['-NoLogo'],
      icon: 'i-mdi-powershell',
      available: true,
      default: true,
    },
    {
      id: 'powershell',
      label: 'Windows PowerShell',
      command: 'powershell',
      args: ['-NoLogo'],
      icon: 'i-mdi-powershell',
      available: true,
      default: false,
    },
    {
      id: 'git-bash',
      label: 'Git Bash',
      command: 'bash',
      args: ['--login', '-i'],
      icon: 'i-mdi-bash',
      available: true,
      default: false,
    },
    {
      id: 'cmd',
      label: 'Command Prompt',
      command: 'cmd',
      args: [],
      icon: 'i-mdi-console',
      available: true,
      default: false,
    },
    {
      id: 'wsl',
      label: 'WSL (Default)',
      command: 'wsl',
      args: [],
      icon: 'i-mdi-linux',
      available: true,
      default: false,
    },
  ],
  TerminalCreate: (args: readonly unknown[]) => {
    const req = objArg(args, 0);
    const sid = strProp(req, 'shell_id', 'pwsh');
    const slabel = SHELL_LABELS[sid] ?? sid;
    const cols = numProp(req, 'cols', 80);
    const rows = numProp(req, 'rows', 24);
    return {
      id: `term-mock-${Date.now()}`,
      repo_path: rawStrProp(req, 'repo_path'),
      shell_id: sid,
      shell_label: slabel,
      title: strProp(req, 'title', slabel),
      pid: 4242,
      cols: cols > 0 ? cols : 80,
      rows: rows > 0 ? rows : 24,
      status: 'running',
      running_task: false,
      created_at: new Date().toISOString(),
    };
  },
  TerminalList: () => [],
  TerminalBuffer: () => '\x1b[32mfabrik-mock-shell\x1b[0m > ',
  TerminalBufferSnapshot: () => ({ data: '', seq: 0 }),
  TerminalActiveCounts: () => ({}),
  TerminalWrite: () => true,
  TerminalResize: () => true,
  TerminalSendSignal: () => true,
  TerminalClose: () => true,
  TerminalCloseRepo: () => true,
  OpenExternalURL: () => true,
};
