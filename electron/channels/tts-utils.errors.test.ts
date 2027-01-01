import { describe, expect, it, vi } from 'vitest';

const database = vi.hoisted(() => ({ getSettings: vi.fn(), getEnabledProviders: vi.fn() }));
vi.mock('../database-sqlite', () => ({ databaseService: database }));
import { TORI_SPEECH_UNAVAILABLE } from '../headless/preview-speech';
import { textToSpeech } from './tts-utils';

describe('Tori source preview has no reviewed speech synthesizer', () => {
    it("is null for the bots' voice replies", async () => {
        expect(await textToSpeech('hi')).toBeNull();
    });

    it('reports explicit unavailability when asked', async () => {
        await expect(textToSpeech('hi', { throwErrors: true })).rejects.toThrow(TORI_SPEECH_UNAVAILABLE);
    });

    it('does not consult providers or settings for synthesis', async () => {
        expect(await textToSpeech('hi', { cloudFailed: 'synthetic' })).toBeNull();
        expect(database.getSettings).not.toHaveBeenCalled();
        expect(database.getEnabledProviders).not.toHaveBeenCalled();
    });
});
