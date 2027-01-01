/**
 * Historical Raft message formatting from upstream Alma (MIT).
 * The optional Raft SDK/service is excluded from independent Tori builds.
 * Kept only as pure helpers for existing historical-message tests: no SDK,
 * credentials, networking, filesystem, listeners or bridge lifecycle.
 */

interface LegacyRaftMessage {
    target: string;
    sender?: { name?: string } | null;
    content?: string | null;
    attachments?: { filename: string }[] | null;
}

/** A Raft conversation's messages, as one Alma user message. Channel messages keep who said them. */
export function raftUserText(messages: LegacyRaftMessage[]): string {
    const lines: string[] = [];
    for (const m of messages) {
        const dm = m.target.startsWith('dm:');
        const body = [m.content?.trim() ?? '', ...(m.attachments ?? []).map(a => `[attachment: ${a.filename}]`)].filter(Boolean).join('\n');
        if (!body) continue;
        const who = m.sender?.name ? `@${m.sender.name}` : 'someone';
        lines.push(dm ? body : `${who}: ${body}`);
    }
    return lines.join('\n\n');
}

/** Raft's conversation key: a thread target (`#general:1a2b3c4d`) is its own conversation. */
export function raftConversationTitle(target: string): string {
    return `Raft ${target}`;
}

/** The answer text of a stored assistant message (text parts, else an AttemptCompletion result). */
export function raftAnswerText(parts: Array<Record<string, any>>): string {
    const text = parts
        .filter(p => !p.parentToolCallId && (p.type === 'text' || p.type === 'output_text') && typeof p.text === 'string')
        .map(p => p.text as string)
        .join('\n')
        .trim();
    const completion = parts.find(p => !p.parentToolCallId && p.type === 'tool-AttemptCompletion' && typeof p.output?.result === 'string');
    const completionText = completion ? String(completion.output.result).trim() : '';
    if (completionText && !text.replace(/\s+/g, ' ').includes(completionText.replace(/\s+/g, ' '))) {
        return [text, completionText].filter(Boolean).join('\n');
    }
    return text;
}
