// The inherited cloud-sync feature is unavailable in independent Tori.
// No startup instance, config path, stored settings or background work.
export function cloudSyncUnavailable(): { error: string; code: string } {
    return {
        error: 'Cloud sync is unavailable in this independent Tori build.',
        code: 'cloud_sync_unavailable',
    };
}
