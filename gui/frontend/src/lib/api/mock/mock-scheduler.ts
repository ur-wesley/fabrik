import type { CanvasQueueJob } from '../../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import {
  numProp,
  objArg,
  rawStrArg,
  rawStrProp,
  strArg,
  strArrayProp,
  strProp,
  strRecordProp,
} from './helpers';
import { mockFeatureGantt } from './mock-gantt';

function mockQueueJob(
  boardID: string,
  id: string,
  title = 'Build ready work · fabrik',
): CanvasQueueJob {
  return {
    id,
    board_id: boardID,
    repo_path: '',
    thought_id: null,
    issue_id: null,
    title,
    kind: 'build',
    lane: 'sequential',
    provider: 'opencode',
    model: 'mock-default',
    status: 'queued',
    position: 0,
    step_index: 0,
    wave: 0,
    log_text: '',
    diff_text: '',
    tokens_in: 0,
    tokens_out: 0,
    error_text: '',
    started_at: null,
    finished_at: null,
    created_at: new Date().toISOString(),
    updated_at: new Date().toISOString(),
  };
}

function mockDropItemWrite(isCreate: boolean, args: readonly unknown[]) {
  const input = objArg(args, 1);
  const boardId = strProp(input, 'BoardID');
  const targetId = strProp(input, 'TargetThoughtID');
  return {
    id: isCreate ? `cd-mock${Math.floor(Math.random() * 1000)}` : strArg(args, 0, 'cd-mock1'),
    project_id: isCreate ? strArg(args, 0, 'cp-demo1') : 'cp-demo1',
    board_id: boardId !== '' ? boardId : null,
    body: strProp(input, 'Body', 'mock drop'),
    kind: strProp(input, 'Kind', 'note'),
    source: strProp(input, 'Source', 'hotkey'),
    tags_json: strProp(input, 'TagsJSON', '[]'),
    status: strProp(input, 'Status', 'unsorted'),
    target_thought_id: targetId !== '' ? targetId : null,
    created_at: new Date().toISOString(),
    updated_at: new Date().toISOString(),
  };
}

function mockOutcomeWrite(isCreate: boolean, args: readonly unknown[]) {
  const input = objArg(args, 1);
  const opt = (key: string): string | null => {
    const val = strProp(input, key);
    return val !== '' ? val : null;
  };
  return {
    id: isCreate ? `co-mock${Math.floor(Math.random() * 1000)}` : strArg(args, 0, 'co-mock1'),
    board_id: isCreate ? strArg(args, 0, 'cb-mock') : 'cb-mock',
    thought_id: opt('ThoughtID'),
    session_id: opt('SessionID'),
    summary: strProp(input, 'Summary', 'mock outcome'),
    status: strProp(input, 'Status', 'pending'),
    target_thought_id: opt('TargetThoughtID'),
    mem_obs_id: opt('MemObsID'),
    created_at: new Date().toISOString(),
    updated_at: new Date().toISOString(),
  };
}

export const SCHEDULER_MOCK_HANDLERS = {
  CanvasListDropItems: () => [],
  CanvasListDropItemsByBoard: () => [],
  CanvasListOutcomes: () => [],
  CanvasListQueueJobs: () => [],
  CanvasListImproveItems: () => [],
  CanvasReorderQueueJobs: () => [],
  CanvasSchedulerTriage: () => [],
  CanvasSchedulerScanImprove: () => [],
  CanvasSchedulerDeepScanImprove: () => [],
  CanvasSchedulerApplyTriage: () => undefined,
  CanvasSchedulerProcessBoard: () => undefined,
  CanvasSchedulerStartBoard: () => undefined,
  CanvasSchedulerCancelJob: () => undefined,
  CanvasGetDropItem: (args: readonly unknown[]) => ({
    id: strArg(args, 0, 'cd-mock1'),
    project_id: 'cp-demo1',
    board_id: null,
    body: 'mock drop thought',
    kind: 'note',
    source: 'hotkey',
    tags_json: '[]',
    status: 'unsorted',
    target_thought_id: null,
    created_at: new Date().toISOString(),
    updated_at: new Date().toISOString(),
  }),
  CanvasCreateDropItem: (args: readonly unknown[]) => mockDropItemWrite(true, args),
  CanvasUpdateDropItem: (args: readonly unknown[]) => mockDropItemWrite(false, args),
  CanvasGetOutcome: (args: readonly unknown[]) => ({
    id: strArg(args, 0, 'co-mock1'),
    board_id: 'cb-mock',
    thought_id: null,
    session_id: null,
    summary: 'mock outcome summary',
    status: 'pending',
    target_thought_id: null,
    mem_obs_id: null,
    created_at: new Date().toISOString(),
    updated_at: new Date().toISOString(),
  }),
  CanvasCreateOutcome: (args: readonly unknown[]) => mockOutcomeWrite(true, args),
  CanvasUpdateOutcome: (args: readonly unknown[]) => mockOutcomeWrite(false, args),
  CanvasGetQueueJob: (args: readonly unknown[]) =>
    mockQueueJob('cb-mock', strArg(args, 0, 'cq-mock1')),
  CanvasCreateQueueJob: (args: readonly unknown[]) =>
    mockQueueJob(strArg(args, 0, 'cb-mock'), `cq-mock${Math.floor(Math.random() * 1000)}`),
  CanvasUpdateQueueJob: (args: readonly unknown[]) =>
    mockQueueJob('cb-mock', strArg(args, 0, 'cq-mock1')),
  CanvasGetImproveItem: (args: readonly unknown[]) => ({
    id: strArg(args, 0, 'ci-mock1'),
    board_id: 'cb-mock',
    repo_path: '',
    category: 'tech-debt',
    title: 'Mock improve',
    rationale: 'mock rationale',
    file_path: '',
    line_start: 0,
    line_end: 0,
    code_snippet: '',
    status: 'open',
    root_thought_id: null,
    issue_id: null,
    created_at: new Date().toISOString(),
    updated_at: new Date().toISOString(),
  }),
  CanvasCreateImproveItem: (args: readonly unknown[]) => {
    const input = objArg(args, 1);
    return {
      id: `ci-mock${Math.floor(Math.random() * 1000)}`,
      board_id: strArg(args, 0, 'cb-mock'),
      repo_path: '',
      category: strProp(input, 'Category', 'tech-debt'),
      title: strProp(input, 'Title', 'Mock improve'),
      rationale: 'mock rationale',
      file_path: '',
      line_start: 0,
      line_end: 0,
      code_snippet: '',
      status: 'open',
      root_thought_id: null,
      issue_id: null,
      created_at: new Date().toISOString(),
      updated_at: new Date().toISOString(),
    };
  },
  CanvasUpdateImproveItem: (args: readonly unknown[]) => {
    const input = objArg(args, 1);
    return {
      id: strArg(args, 0, 'ci-mock1'),
      board_id: 'cb-mock',
      repo_path: '',
      category: strProp(input, 'Category', 'tech-debt'),
      title: strProp(input, 'Title', 'Mock improve'),
      rationale: 'mock rationale',
      file_path: '',
      line_start: 0,
      line_end: 0,
      code_snippet: '',
      status: 'open',
      root_thought_id: null,
      issue_id: null,
      created_at: new Date().toISOString(),
      updated_at: new Date().toISOString(),
    };
  },
  CanvasFeatureGantt: mockFeatureGantt,
  CanvasSchedulerPreviewJob: (args: readonly unknown[]) => {
    const jobID = strArg(args, 0, 'cq-mock1');
    return {
      job_id: jobID,
      kind: 'build',
      lane: 'sequential',
      status: 'queued',
      provider: 'opencode',
      model: 'mock-default',
      repo_path: '/repo',
      wave: 0,
      prompt_markdown: `# Execution Context Packet\n\nMock preview for queued build job \`${jobID}\`.`,
    };
  },
  CanvasSchedulerEnqueue: (args: readonly unknown[]) => {
    const boardID = strArg(args, 0, 'cb-mock');
    const rawIn = objArg(args, 1);
    const thoughtId = strProp(rawIn, 'ThoughtID');
    const issueId = strProp(rawIn, 'IssueID');
    const rawTitle = rawStrProp(rawIn, 'Title').trim();
    const title = rawTitle || issueId || 'Build ready work';
    return {
      id: `cq-mock${Math.floor(Math.random() * 1000)}`,
      board_id: boardID,
      repo_path: rawStrProp(rawIn, 'RepoPath'),
      thought_id: thoughtId !== '' ? thoughtId : null,
      issue_id: issueId !== '' ? issueId : null,
      title,
      kind: strProp(rawIn, 'Kind', 'build'),
      lane: strProp(rawIn, 'Lane', 'sequential'),
      provider: strProp(rawIn, 'Provider', 'opencode'),
      model: strProp(rawIn, 'Model', 'mock-default'),
      status: strProp(rawIn, 'Status', 'queued'),
      position: numProp(rawIn, 'Position', 0),
      agent: rawStrProp(rawIn, 'Agent'),
      allowed_subagents: strArrayProp(rawIn, 'AllowedSubagents'),
      subagent_models: strRecordProp(rawIn, 'SubagentModels'),
      log_text: '',
      diff_text: '',
      tokens_in: 0,
      tokens_out: 0,
      error_text: '',
      started_at: null,
      finished_at: null,
      created_at: new Date().toISOString(),
      updated_at: new Date().toISOString(),
      run_id: '',
      depends_on_job_id: '',
      step_index: 0,
      wave: 0,
    };
  },
  CanvasSchedulerEnqueueSubtreeBuild: (args: readonly unknown[]) => {
    const boardID = strArg(args, 0, 'cb-mock');
    const rawIn = objArg(args, 1);
    const thoughtID = strProp(rawIn, 'thought_id', 'ct-mock');
    const runID = `cqr-mock${Math.floor(Math.random() * 1000)}`;
    const mkJob = (kind: string, step: number, dep: string): CanvasQueueJob => ({
      id: `cq-mock${step}-${Math.floor(Math.random() * 1000)}`,
      board_id: boardID,
      repo_path: rawStrProp(rawIn, 'repo_path'),
      thought_id: thoughtID,
      issue_id: null,
      title: kind === 'verify' ? 'Verify' : 'Build',
      kind,
      lane: 'sequential',
      provider: strProp(rawIn, 'provider', 'opencode'),
      model: strProp(rawIn, 'model', 'mock-default'),
      status: 'queued',
      position: step,
      agent: kind === 'build' ? rawStrProp(rawIn, 'agent') : '',
      allowed_subagents: kind === 'build' ? strArrayProp(rawIn, 'allowed_subagents') : [],
      subagent_models: kind === 'build' ? strRecordProp(rawIn, 'subagent_models') : {},
      log_text: '',
      diff_text: '',
      tokens_in: 0,
      tokens_out: 0,
      error_text: '',
      started_at: null,
      finished_at: null,
      created_at: new Date().toISOString(),
      updated_at: new Date().toISOString(),
      run_id: runID,
      depends_on_job_id: dep,
      step_index: step,
      wave: step,
    });
    const j0 = mkJob('build', 0, '');
    const j1 = mkJob('verify', 1, j0.id);
    return { run_id: runID, jobs: [j0, j1] };
  },
  CanvasSchedulerRetryRun: (args: readonly unknown[]) => {
    const boardID = strArg(args, 0, 'cb-mock');
    const runID = strArg(args, 1, 'cqr-mock');
    const job = {
      ...mockQueueJob(boardID, `cq-retry-${Math.floor(Math.random() * 1000)}`, 'Retry build'),
      run_id: `${runID}-retry`,
      depends_on_job_id: '',
      step_index: 0,
      wave: 0,
    };
    return { run_id: `${runID}-retry`, jobs: [job] };
  },
  CanvasSchedulerRetryFromJob: (args: readonly unknown[]) => {
    const boardID = strArg(args, 0, 'cb-mock');
    const job = {
      ...mockQueueJob(boardID, `cq-retry-${Math.floor(Math.random() * 1000)}`, 'Retry build'),
      run_id: 'cqr-mock-retry',
      depends_on_job_id: '',
      step_index: 0,
      wave: 0,
    };
    return { run_id: 'cqr-mock-retry', jobs: [job] };
  },
  CanvasSchedulerRollup: (args: readonly unknown[]) => {
    const targetThoughtID = rawStrArg(args, 2);
    const sessionID = rawStrArg(args, 4);
    return {
      id: `co-mock${Math.floor(Math.random() * 1000)}`,
      board_id: strArg(args, 0, 'cb-mock'),
      thought_id: null,
      session_id: sessionID !== '' ? sessionID : null,
      summary: strArg(args, 3, 'mock rollup outcome'),
      status: 'pending',
      target_thought_id: targetThoughtID !== '' ? targetThoughtID : null,
      mem_obs_id: null,
      created_at: new Date().toISOString(),
      updated_at: new Date().toISOString(),
    };
  },
  CanvasSchedulerImportImprove: (args: readonly unknown[]) => ({
    id: `ct-mock${Math.floor(Math.random() * 1000)}`,
    board_id: strArg(args, 0, 'cb-mock'),
    branch_id: null,
    kind: 'root',
    title: 'Mock scheduler thought',
    body: 'mock scheduler thought',
    issue_id: null,
    issue_repo: null,
    file_refs_json: '[]',
    meta_json: '{}',
    created_at: new Date().toISOString(),
    updated_at: new Date().toISOString(),
  }),
  CanvasSchedulerOpenIssueAsRoot: (args: readonly unknown[]) => ({
    id: `ct-mock${Math.floor(Math.random() * 1000)}`,
    board_id: strArg(args, 0, 'cb-mock'),
    branch_id: null,
    kind: 'root',
    title: 'Mock scheduler thought',
    body: 'mock scheduler thought',
    issue_id: null,
    issue_repo: null,
    file_refs_json: '[]',
    meta_json: '{}',
    created_at: new Date().toISOString(),
    updated_at: new Date().toISOString(),
  }),
};
