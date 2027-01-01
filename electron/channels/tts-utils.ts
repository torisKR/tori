/**
 * Shared TTS (Text-to-Speech) utilities used by Discord, Telegram, and Feishu bridges.
 */

import * as fs from 'fs';
import { TORI_SPEECH_UNAVAILABLE } from '../headless/preview-speech';
import { execFile } from 'child_process';
import { promisify } from 'util';
import { databaseService } from '../database-sqlite';

const execFileAsync = promisify(execFile);

export interface TtsSettings {
    enabled: boolean;
    provider: 'openai' | 'elevenlabs' | 'local';
    apiKey: string;
    voiceId?: string;
    modelId?: string;
}

/** Get OpenAI API key from providers database */
export function getOpenAIApiKey(): string | null {
    try {
        const providers = databaseService.getEnabledProviders();
        const openaiProviders = providers.filter((p: Record<string, unknown>) => p.type === 'openai' && p.apiKey && p.apiKey !== 'dummy');
        const realOpenai = openaiProviders.find((p: Record<string, unknown>) => !p.baseURL);
        return (realOpenai?.apiKey as string) || (openaiProviders[0]?.apiKey as string) || null;
    } catch {
        return null;
    }
}

/** Build env with proxy settings for subprocess */
export function getProxyEnv(): NodeJS.ProcessEnv {
    const env: NodeJS.ProcessEnv = { ...process.env };
    try {
        const settingsRow = databaseService.getSettings();
        if (settingsRow) {
            const settings = JSON.parse(settingsRow.settingsData);
            const proxy = settings?.network?.proxy;
            if (proxy) {
                env.HTTP_PROXY = proxy;
                env.HTTPS_PROXY = proxy;
                env.http_proxy = proxy;
                env.https_proxy = proxy;
            }
        }
    } catch {
        /* */
    }
    return env;
}

/**
 * Tori's source build has no reviewed speech engine. Preserve text replies
 * without reading an inherited voice setting or asking a provider to choose.
 */
export function shouldSendVoiceReply(_isVoiceInput?: boolean): boolean | 'smart' {
    return false;
}

export async function shouldSendVoiceSmart(_replyText: string, _isVoiceInput: boolean, _isGroupChat: boolean, _recentContextLines?: string): Promise<boolean> {
    return false;
}

/** There is no configured synthesis engine in this source-preview build. */
export function getTtsSettings(): TtsSettings | null {
    return null;
}

/** Convert audio buffer to OGG/Opus format using ffmpeg */
export async function convertToOpus(inputBuffer: Buffer): Promise<Buffer> {
    const id = Math.random().toString(36).slice(2, 10);
    const tmpIn = `/tmp/alma-tts-in-${id}.mp3`;
    const tmpOut = `/tmp/alma-tts-out-${id}.ogg`;

    await fs.promises.writeFile(tmpIn, inputBuffer);
    try {
        await execFileAsync('ffmpeg', ['-y', '-i', tmpIn, '-c:a', 'libopus', '-b:a', '64k', '-ar', '48000', '-ac', '1', tmpOut], {
            timeout: 15000,
            windowsHide: true,
        });
        return await fs.promises.readFile(tmpOut);
    } finally {
        await Promise.all([fs.promises.rm(tmpIn, { force: true }), fs.promises.rm(tmpOut, { force: true })]);
    }
}

/**
 * Speech synthesis is not part of the reviewed source graph. Best-effort
 * channel replies fall back to text. Explicit synthesis callers get an
 * unavailable error instead of a fake voice or a legacy file lookup.
 */
export async function textToSpeech(_text: string, opts: { throwErrors?: boolean; cloudFailed?: string } = {}): Promise<Buffer | null> {
    if (opts.throwErrors) throw new Error(TORI_SPEECH_UNAVAILABLE);
    return null;
}
