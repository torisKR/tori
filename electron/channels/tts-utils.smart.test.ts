import { beforeEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({ toolModel: vi.fn(), resolveModel: vi.fn(), generateText: vi.fn() }));
vi.mock('../database-sqlite', () => ({ databaseService: {} }));
vi.mock('../tool-model', () => ({ getEffectiveToolModel: mocks.toolModel }));
vi.mock('../model-utils', () => ({ parseModelString: (value: string) => ({ providerId: value.split(':')[0], modelId: value.split(':').slice(1).join(':') }) }));
vi.mock('../ai-model', () => ({ getAIModelByProviderId: mocks.resolveModel }));
vi.mock('ai', () => ({ generateText: mocks.generateText }));
import { getTtsSettings, shouldSendVoiceReply, shouldSendVoiceSmart } from './tts-utils';

beforeEach(() => vi.resetAllMocks());
describe('Tori source preview voice decisions stay text-only', () => {
    it('does not resolve a model or send a decision prompt', async () => {
        mocks.toolModel.mockResolvedValue({ model: 'fixture:namespace:model' });
        mocks.resolveModel.mockResolvedValue({ modelId: 'namespace:model' });
        mocks.generateText.mockResolvedValue({ text: 'VOICE' });
        expect(await shouldSendVoiceSmart('你好', false, true, '[fixture]: 早上好')).toBe(false);
        expect(mocks.toolModel).not.toHaveBeenCalled();
        expect(mocks.resolveModel).not.toHaveBeenCalled();
        expect(mocks.generateText).not.toHaveBeenCalled();
    });
    it('does not call the SDK when no model resolves', async () => {
        mocks.toolModel.mockResolvedValue({ model: 'fixture:missing' });
        mocks.resolveModel.mockResolvedValue(null);
        expect(await shouldSendVoiceSmart('你好', false, false)).toBe(false);
        expect(mocks.generateText).not.toHaveBeenCalled();
    });
    it('preserves text even with inbound voice', async () => {
        expect(await shouldSendVoiceSmart('你好', true, false)).toBe(false);
        expect(shouldSendVoiceReply(true)).toBe(false);
        expect(getTtsSettings()).toBeNull();
        expect(mocks.toolModel).not.toHaveBeenCalled();
        expect(mocks.generateText).not.toHaveBeenCalled();
    });
    it('returns a text decision when model initialization fails', async () => {
        mocks.toolModel.mockResolvedValue({ model: 'fixture:unavailable' });
        mocks.resolveModel.mockRejectedValue(new Error('fixture unavailable'));
        expect(await shouldSendVoiceSmart('你好', false, false)).toBe(false);
        expect(mocks.generateText).not.toHaveBeenCalled();
    });
});
