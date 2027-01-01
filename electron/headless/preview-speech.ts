import type express from 'express';

// Held voice/cloning runtimes and their assets were deliberately excluded
// from the Tori source import. This is an unconditional build capability
// boundary, not a mutable environment switch or an alternate speech engine.
export const TORI_SPEECH_UNAVAILABLE = 'Speech synthesis is unavailable in Tori source preview';

function unavailable(_req: express.Request, res: express.Response): void {
    res.status(503).json({ error: TORI_SPEECH_UNAVAILABLE });
}

export function registerUnavailableSpeechRoutes(app: express.Express): void {
    // A mounted middleware handles the entire speech family, including future
    // descendants, without inspecting data or presenting fake engine state.
    app.use('/api/tts/speech', unavailable);
    app.post('/api/tts/generate', unavailable);
}

export function registerUnavailableSpeechBridge(app: express.Express, authorized: (req: express.Request) => boolean): void {
    app.post('/__alma_go/tts', (req, res) => {
        if (!authorized(req)) return res.status(403).end();
        unavailable(req, res);
    });
}
