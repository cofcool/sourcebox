package net.cofcool.sourcebox.data

class IncrementalSyncEngine {
    suspend fun <Change> synchronize(
        readPendingChanges: suspend () -> List<Change>,
        pushChange: suspend (Change) -> Unit,
        pullChanges: suspend () -> Unit
    ) {
        for (change in readPendingChanges()) {
            pushChange(change)
        }
        pullChanges()
    }
}
