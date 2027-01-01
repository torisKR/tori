// Source Preview has no verified credential-store identity. Do not fall back
// to the inherited Alma keys, legacy data, or a keyless plaintext format.
export const PREVIEW_CREDENTIAL_STORAGE_ERROR = 'Tori Source Preview: credential storage is disabled';

export function previewCredentialsDisabled(env: Record<string, string | undefined> = process.env): boolean {
    // A caller-supplied environment may narrow access, never override the
    // actual process-wide preview marker.
    return process.env.TORI_SOURCE_PREVIEW === '1' || env.TORI_SOURCE_PREVIEW === '1';
}

export function requireCredentialStorage(env: Record<string, string | undefined> = process.env): void {
    if (previewCredentialsDisabled(env)) throw new Error(PREVIEW_CREDENTIAL_STORAGE_ERROR);
}

// Windows environment names are case-insensitive; also scrub every spelling
// on POSIX so a preview child cannot inherit any spelling of these identities.
const secureStoreEnvironment = new Set([
    'ALMA_SAFE_STORAGE_KEY',
    'ALMA_SAFE_STORAGE_ELECTRON_KEY',
    'ALMA_SAFE_STORAGE_ELECTRON_CBC_KEY',
    'ALMA_KEYCHAIN_SERVICE',
    'ALMA_NATIVE_IDENTIFIER',
]);

export function discardPreviewSecureStoreEnvironment(env: Record<string, string | undefined>): void {
    for (const name of Object.keys(env)) {
        if (secureStoreEnvironment.has(name.toUpperCase())) delete env[name];
    }
}
