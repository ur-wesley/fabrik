import { describe, expect, it } from 'bun:test';
import {
  blockingCopyFor,
  envStatusLabel,
  envStatusTone,
  isTerminalEnvStatus,
  isTransientEnvStatus,
} from './env-status';
import { formatCountdown, shortFingerprint } from './env-format';

describe('env status helpers', () => {
  it('classifies transient and terminal statuses', () => {
    expect(isTransientEnvStatus('offline')).toBe(true);
    expect(isTransientEnvStatus('reconnecting')).toBe(true);
    expect(isTransientEnvStatus('connecting')).toBe(true);
    expect(isTransientEnvStatus('connected')).toBe(false);
    expect(isTerminalEnvStatus('version-mismatch')).toBe(true);
    expect(isTerminalEnvStatus('pin-mismatch')).toBe(true);
    expect(isTerminalEnvStatus('revoked')).toBe(true);
    expect(isTerminalEnvStatus('offline')).toBe(false);
  });

  it('maps statuses to tones and labels', () => {
    expect(envStatusTone('connected')).toBe('success');
    expect(envStatusTone('reconnecting')).toBe('warning');
    expect(envStatusTone('revoked')).toBe('danger');
    expect(envStatusLabel('pin-mismatch')).toBe('Certificate changed');
    expect(envStatusLabel('unknown-thing')).toBe('unknown-thing');
  });

  it('explains each terminal status with the exact copy', () => {
    expect(blockingCopyFor('version-mismatch', '2.1.0', '3.0.0').body).toBe(
      'Server is v2.1.0, this app is v3.0.0. Update the server (fabrik-server) or this app.',
    );
    expect(blockingCopyFor('pin-mismatch', '', '3.0.0').body).toBe(
      "The server's certificate changed. If you rotated it, forget and re-pair. Otherwise someone may be intercepting the connection.",
    );
    expect(blockingCopyFor('revoked', '', '3.0.0').body).toBe(
      'This device was revoked on the server. Re-pair to continue.',
    );
  });

  it('falls back to clean copy for version-mismatch without a server version', () => {
    expect(blockingCopyFor('version-mismatch', '', '3.0.0')).toEqual({
      title: 'Server version mismatch',
      body: 'Server version is incompatible with this app (v3.0.0). Update the server (fabrik-server) or this app.',
    });
    expect(blockingCopyFor('version-mismatch', '   ', '3.0.0').body).toBe(
      'Server version is incompatible with this app (v3.0.0). Update the server (fabrik-server) or this app.',
    );
  });
});

describe('env formatting helpers', () => {
  it('shortens long fingerprints and keeps short ones', () => {
    expect(shortFingerprint('sha256:0123456789abcdef0123456789abcdef')).toBe('sha256:0123…abcdef');
    expect(shortFingerprint('abc')).toBe('abc');
  });

  it('formats countdowns as mm:ss and clamps at zero', () => {
    expect(formatCountdown(600_000)).toBe('10:00');
    expect(formatCountdown(65_400)).toBe('01:05');
    expect(formatCountdown(-5)).toBe('00:00');
  });
});
