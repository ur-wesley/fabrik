import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import type { SubagentModelMap } from '../../lib/build-orchestration';
import {
  OrchestratorPickerPopover,
  computeOrchestratorPopoverLayout,
} from './orchestrator-picker-popover';

describe('OrchestratorPickerPopover', () => {
  test('switches orchestrator, applies presets, toggles subagents, routes models, and warns without builder', async () => {
    const changes: {
      agent: string;
      subagents: readonly string[];
      subagentModels: SubagentModelMap;
    }[] = [];
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <OrchestratorPickerPopover
          agent="orchestrator"
          allowedSubagents={['explore', 'tester']}
          subagentModels={{ explore: 'google/gemini-2.5-flash' }}
          fastSubagentModel="fast-scout-1"
          modelOptions={[
            { value: 'anthropic/claude-opus-4-1', label: 'Claude Opus 4.1' },
            { value: 'google/gemini-2.5-flash', label: 'Gemini 2.5 Flash' },
          ]}
          onChange={(agent, subagents, subagentModels) => {
            changes.push({ agent, subagents, subagentModels });
          }}
        />
      ),
      host,
    );
    try {
      const trigger = host.querySelector(
        'button[aria-label="Select build orchestrator and subagents"]',
      ) as HTMLButtonElement | null;
      expect(trigger).not.toBeNull();
      expect(trigger?.textContent).toContain('Orchestrator');
      expect(trigger?.textContent).toContain('2');

      trigger?.click();
      await new Promise((r) => setTimeout(r, 20));

      const dialog = document.querySelector(
        '[role="dialog"][aria-label="Build orchestrator and usable subagents"]',
      ) as HTMLElement | null;
      expect(dialog).not.toBeNull();
      expect(dialog?.querySelector('[data-scroll-body="true"]')).not.toBeNull();
      expect(dialog?.textContent).toContain('Orchestrator never edits files directly');

      const directBtn = dialog?.querySelector(
        'button[aria-label="Orchestrator Direct Builder"]',
      ) as HTMLButtonElement | null;
      directBtn?.click();
      expect(changes.at(-1)).toEqual({
        agent: 'queue-build',
        subagents: ['explore', 'tester'],
        subagentModels: { explore: 'google/gemini-2.5-flash' },
      });

      const builderToggle = dialog?.querySelector(
        'button[aria-label="Toggle Builder subagent"]',
      ) as HTMLButtonElement | null;
      builderToggle?.click();
      expect(changes.at(-1)).toEqual({
        agent: 'orchestrator',
        subagents: ['explore', 'tester', 'builder'],
        subagentModels: { explore: 'google/gemini-2.5-flash' },
      });

      const scoutsFastBtn = [...(dialog?.querySelectorAll('button') ?? [])].find(
        (btn) => btn.textContent?.trim() === 'Scouts Fast',
      );
      scoutsFastBtn?.click();
      expect(changes.at(-1)?.subagentModels).toEqual({
        explore: 'fast',
        researcher: 'fast',
        planner: 'fast',
        briefer: 'fast',
      });

      const exploreModelTrigger = dialog?.querySelector(
        '[aria-label="Model for Explore subagent"]',
      ) as HTMLElement | null;
      expect(exploreModelTrigger).not.toBeNull();

      const fullPreset = [...(dialog?.querySelectorAll('button') ?? [])].find(
        (btn) => btn.textContent?.trim() === 'Full Audit',
      );
      fullPreset?.click();
      expect(changes.at(-1)?.subagents).toContain('security');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('shows a cross-provider badge when a subagent routes to another provider', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <OrchestratorPickerPopover
          agent="orchestrator"
          allowedSubagents={['explore', 'builder']}
          subagentModels={{ explore: 'opencode:deepseek-v4.1-flash' }}
          parentProvider="claude"
          modelOptions={[
            { value: 'opencode:deepseek-v4.1-flash', label: 'OpenCode · DeepSeek V4.1 Flash' },
            { value: 'claude:claude-opus-4-1', label: 'Claude Code · Opus 4.1' },
          ]}
          onChange={() => undefined}
        />
      ),
      host,
    );
    try {
      const trigger = host.querySelector(
        'button[aria-label="Select build orchestrator and subagents"]',
      ) as HTMLButtonElement | null;
      trigger?.click();
      await new Promise((r) => setTimeout(r, 20));
      const dialog = document.querySelector(
        '[role="dialog"][aria-label="Build orchestrator and usable subagents"]',
      ) as HTMLElement | null;
      expect(dialog).not.toBeNull();
      expect(dialog?.textContent).toContain('via MCP');
      expect(
        dialog?.querySelector('[data-cross-provider="OpenCode"]')?.textContent ?? '',
      ).toContain('via MCP');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('bounds maxHeight to available window height and flips side when cramped', () => {
    const shortBelow = computeOrchestratorPopoverLayout({
      rect: { left: 40, top: 360, bottom: 384 },
      viewport: { width: 1000, height: 480 },
      placement: 'bottom',
    });
    expect(shortBelow.bottom).toBe(480 - 360 + 6);
    expect(shortBelow.top).toBeUndefined();
    expect(shortBelow.maxHeight).toBe(346);

    const tallEnoughBelow = computeOrchestratorPopoverLayout({
      rect: { left: 40, top: 80, bottom: 104 },
      viewport: { width: 1000, height: 500 },
      placement: 'bottom',
    });
    expect(tallEnoughBelow.top).toBe(110);
    expect(tallEnoughBelow.bottom).toBeUndefined();
    expect(tallEnoughBelow.maxHeight).toBe(382);

    const crampedEverywhere = computeOrchestratorPopoverLayout({
      rect: { left: 900, top: 100, bottom: 124 },
      viewport: { width: 500, height: 220 },
      placement: 'bottom',
    });
    expect(crampedEverywhere.top).toBeGreaterThanOrEqual(8);
    expect((crampedEverywhere.top ?? 0) + crampedEverywhere.maxHeight).toBeLessThanOrEqual(212);
    expect(crampedEverywhere.left).toBeLessThanOrEqual(500 - 384 - 8);
  });
});
