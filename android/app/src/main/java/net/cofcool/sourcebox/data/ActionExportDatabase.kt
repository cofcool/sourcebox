package net.cofcool.sourcebox.data

import android.content.ContentValues
import android.content.Context
import android.database.Cursor
import android.database.sqlite.SQLiteDatabase
import android.database.sqlite.SQLiteOpenHelper
import androidx.core.database.sqlite.transaction
import java.io.IOException
import java.net.URLDecoder
import java.nio.charset.StandardCharsets
import java.security.MessageDigest
import java.util.Locale

data class PendingChange(
    val id: Long,
    val entity: String,
    val entityId: String,
    val operation: String,
    val targetId: String? = null,
    val action: ActionRecord? = null,
    val habit: HabitDefinition? = null,
    val comments: List<ActionComment> = emptyList(),
    val checklist: ActionCheckList? = null,
    val checklists: List<ActionCheckList> = emptyList(),
    val command: CommandRecord? = null,
    val photoAlbum: PhotoAlbum? = null,
    val photo: PhotoRecord? = null,
    val recommendation: RecommendRecord? = null
)

data class ActionDimensionCount(
    val name: String,
    val count: Int
)

data class ActionStatistics(
    val total: Int,
    val statusCounts: List<ActionDimensionCount>,
    val categoryCounts: List<ActionDimensionCount>,
    val typeCounts: List<ActionDimensionCount>,
    val statusOptions: List<String>,
    val categoryOptions: List<String>
)

data class TimerDailyStatistic(
    val date: String,
    val workMinutes: Long,
    val breakMinutes: Long
)

class ActionExportDatabase(context: Context) :
    SQLiteOpenHelper(context, DATABASE_NAME, null, DATABASE_VERSION) {

    override fun onCreate(db: SQLiteDatabase) {
        createTables(db)
    }

    override fun onUpgrade(db: SQLiteDatabase, oldVersion: Int, newVersion: Int) {
        dropTables(db)
        createTables(db)
    }

    fun replaceExportData(
        actions: List<ActionExport>,
        commands: List<CommandRecord>,
        actionTypes: ActionTypeResponse,
        photos: PhotoExport,
        recommendations: List<RecommendRecord>,
        syncedAt: Map<String, String>,
        fullSnapshotDatasets: Set<String> = emptySet(),
        forceFullSnapshot: Boolean = false
    ) {
        validateIds(actions.map { it.record.id }, "行动记录")
        validateIds(commands.mapNotNull { it.id }, "命令")
        validateIds(recommendations.map { it.id }, "推荐")
        validateIds(photos.albums.map { it.id }, "照片相册")
        validateIds(photos.photos.map { it.id }, "照片")
        validateIds(photos.smartAlbums.map { it.id }, "智能相册")

        val db = writableDatabase
        db.transaction {
            val datasets = if (forceFullSnapshot) {
                SYNCED_DATASETS
            } else {
                fullSnapshotDatasets
            }
            if (forceFullSnapshot) {
                clearSyncedData(this)
            } else {
                if ("actions" in datasets) clearActions(this)
                if ("commands" in datasets) {
                    delete(TABLE_COMMANDS, null, null)
                    delete(TABLE_COMMAND_TAGS, null, null)
                }
                if ("recommendations" in datasets) delete(TABLE_RECOMMENDATIONS, null, null)
                if ("photo_albums" in datasets) delete(TABLE_PHOTO_ALBUMS, null, null)
                if ("photos" in datasets) delete(TABLE_PHOTOS, null, null)
                if ("smart_albums" in datasets) delete(TABLE_SMART_ALBUMS, null, null)
            }

            actions.forEach { replaceActionExport(this, it) }
            commands.forEach { upsertCommand(this, it) }
            recommendations.forEach { upsertRecommendation(this, it) }
            photos.albums.forEach { upsertPhotoAlbum(this, it) }
            photos.photos.forEach { upsertPhoto(this, it) }
            photos.smartAlbums.forEach { upsertSmartAlbum(this, it) }
            replaceTypes(this, actionTypes)
            syncedAt.forEach { (dataset, cursor) ->
                val values = ContentValues().apply {
                    put("dataset", dataset)
                    put("synced_at", cursor)
                }
                val inserted = insertWithOnConflict(
                    TABLE_SYNC,
                    null,
                    values,
                    SQLiteDatabase.CONFLICT_REPLACE
                )
                check(inserted != -1L) { "更新同步游标失败：$dataset" }
            }
        }
    }

    fun notes(): List<NoteRecord> =
        readRows(
            readableDatabase,
            "SELECT * FROM $TABLE_NOTES WHERE state = 'NORMAL' ORDER BY date DESC"
        ) { it.note() }

    fun saveNote(note: NoteRecord) {
        val prepared = note.copy(
            date = note.date ?: currentDateTime(),
            updateTime = currentDateTime()
        )
        val values = ContentValues().apply {
            put("id", prepared.id)
            put("content", prepared.content)
            put("date", prepared.date)
            put("state", prepared.state)
            put("update_time", prepared.updateTime)
        }
        upsert(writableDatabase, TABLE_NOTES, values)
    }

    fun deleteNote(id: String) {
        writableDatabase.delete(TABLE_NOTES, "id = ?", arrayOf(id))
    }

    fun recommendations(): List<RecommendRecord> {
        val byAction = readRecommendations(readableDatabase).associateBy { it.dataId }.toMutableMap()
        pendingChanges().filter { it.entity == ENTITY_RECOMMENDATION }.forEach { change ->
            byAction.remove(change.entityId)
            if (change.operation == OP_SAVE) {
                change.recommendation?.let { byAction[change.entityId] = it }
            }
        }
        return byAction.values.sortedBy { it.id }
    }

    fun replaceRecommendations(recommendations: List<RecommendRecord>) {
        validateIds(recommendations.map { it.id }, "推荐")
        val db = writableDatabase
        db.transaction {
            delete(TABLE_RECOMMENDATIONS, null, null)
            recommendations.forEach { upsertRecommendation(this, it) }
        }
    }

    fun saveRecommendation(recommendation: RecommendRecord) {
        require(recommendation.id.isNotBlank()) { "推荐记录 ID 不能为空" }
        require(recommendation.dataId.isNotBlank()) { "推荐数据 ID 不能为空" }
        markRecommendationDirty(recommendation.dataId, true)
    }

    fun deleteRecommendation(id: String) {
        val recommendation = recommendations().firstOrNull { it.id == id }
            ?: throw IOException("本地找不到推荐：$id")
        markRecommendationDirty(recommendation.dataId, false)
    }

    fun markRecommendationDirty(actionId: String, recommended: Boolean) {
        require(actionId.isNotBlank()) { "行动 ID 不能为空" }
        enqueueChange(
            PendingChange(
                id = 0,
                entity = ENTITY_RECOMMENDATION,
                entityId = actionId,
                operation = if (recommended) OP_SAVE else OP_DELETE,
                recommendation = if (recommended) localRecommendation(actionId) else null
            )
        )
    }

    fun photoAlbums(): List<PhotoAlbum> =
        effectivePhotoAlbums().filter { it.status == STATUS_NORMAL }.sortedBy { it.id }

    fun markPhotoAlbumDirty(album: PhotoAlbum): PhotoAlbum {
        val now = currentDateTime()
        val prepared = album.copy(
            id = album.id.ifBlank { java.util.UUID.randomUUID().toString() },
            createTime = album.createTime ?: now,
            updateTime = now
        )
        enqueueChange(
            PendingChange(
                id = 0,
                entity = ENTITY_PHOTO_ALBUM,
                entityId = prepared.id,
                operation = OP_ALBUM_SAVE,
                photoAlbum = prepared
            )
        )
        return prepared
    }

    fun markPhotoAlbumDeleted(id: String) {
        val album = effectivePhotoAlbums().firstOrNull { it.id == id }
            ?: throw IOException("本地找不到照片相册：$id")
        val deleted = album.copy(status = STATUS_DELETED, updateTime = currentDateTime())
        enqueueChange(
            PendingChange(
                id = 0,
                entity = ENTITY_PHOTO_ALBUM,
                entityId = id,
                operation = OP_ALBUM_DELETE,
                photoAlbum = deleted
            )
        )
    }

    fun markPhotoTrashed(id: String) {
        val photo = effectivePhotos().firstOrNull { it.id == id }
            ?: throw IOException("本地找不到照片：$id")
        val now = currentDateTime()
        enqueueChange(
            PendingChange(
                id = 0,
                entity = ENTITY_PHOTO,
                entityId = id,
                operation = OP_PHOTO_TRASH,
                photo = photo.copy(status = STATUS_TRASH, trashedAt = now, updateTime = now)
            )
        )
    }

    fun markPhotoRestored(id: String) {
        val photo = effectivePhotos().firstOrNull { it.id == id }
            ?: throw IOException("本地找不到照片：$id")
        enqueueChange(
            PendingChange(
                id = 0,
                entity = ENTITY_PHOTO,
                entityId = id,
                operation = OP_PHOTO_RESTORE,
                photo = photo.copy(status = STATUS_NORMAL, trashedAt = null, updateTime = currentDateTime())
            )
        )
    }

    fun photoAlbumPhotos(albumId: String): List<PhotoRecord> =
        effectivePhotos()
            .filter { it.albumId == albumId && it.status == STATUS_NORMAL }
            .sortedBy { it.id }

    fun trashPhotos(): List<PhotoRecord> =
        effectivePhotos().filter { it.status == STATUS_TRASH }.sortedBy { it.id }

    fun commands(query: String): List<CommandRecord> {
        val trimmed = query.trim()
        val parameters = if (trimmed.contains('=')) parseQuery(trimmed) else emptyMap()
        val cmdSearch = parameters["cmd"]
        if (!cmdSearch.isNullOrEmpty()) {
            return effectiveCommands()
                .filter { it.cmd.contains(cmdSearch, ignoreCase = true) }
                .sortedByDescending { it.frequency ?: 0 }
                .take(6)
        }

        val search = parameters["q"] ?: trimmed.removePrefix("?")
        val tokens = if (search == "ALL") emptyList() else search.split(" ").filter(String::isNotBlank)
        return effectiveCommands()
            .filter { command ->
                parameters["id"].isNullOrBlank() || command.id == parameters["id"]
            }
            .filter { command ->
                parameters["alias"].isNullOrBlank() || command.alias == parameters["alias"]
            }
            .filter { command ->
                tokens.all { token ->
                    when {
                        token.startsWith("@") -> command.alias == token
                        token.startsWith("#") -> command.tags.orEmpty().contains(token)
                        else -> command.id == token.md5()
                    }
                }
            }
            .sortedByDescending { it.createTime.orEmpty() }
            .take(50)
    }

    fun actions(prefix: String, query: String, page: Int = 1, size: Int = 15): List<ActionRecord> {
        require(page > 0 && size > 0) { "page and size must be positive" }
        val parameters = parseQuery(query)
        val stateFilter = parameters["state"]
            ?.split(',')
            ?.map(String::trim)
            ?.filter(String::isNotBlank)
            .orEmpty()
        val nameSearch = if (prefix == "record") {
            parameters["name"] ?: query.takeUnless { it.contains('=') }?.trim().orEmpty()
        } else {
            parameters["name"].orEmpty()
        }
        val filtered = effectiveActionExports().values
            .map { it.record }
            .filter { it.type == prefix }
            .filter { nameSearch.isBlank() || it.name.contains(nameSearch, ignoreCase = true) }
            .filter { prefix != "record" || parameters["category"].isNullOrBlank() || it.category == parameters["category"] }
            .filter {
                prefix != "record" || parameters["startyear"].isNullOrBlank() ||
                    it.start.orEmpty().startsWith(parameters.getValue("startyear"))
            }
            .filter {
                prefix != "record" || parameters["endyear"].isNullOrBlank() ||
                    it.end.orEmpty().startsWith(parameters.getValue("endyear"))
            }
            .filter {
                prefix != "record" || parameters["label"].isNullOrBlank() ||
                    it.labels.orEmpty().split(',').any {
                        label -> label.trim().equals(parameters.getValue("label").trim(), ignoreCase = true)
                    }
            }
            .filter { prefix == "record" || parameters["id"].isNullOrBlank() || it.id == parameters["id"] }
            .filter { stateFilter.isEmpty() || it.state in stateFilter }
            .filter { prefix == "record" || parameters["category"].isNullOrBlank() || it.category == parameters["category"] }
        val sorted = if (prefix == "todo" || prefix == "record") {
            filtered.sortedWith(
                compareByDescending<ActionRecord> { it.start.orEmpty() }
                    .thenByDescending { it.createTime.orEmpty() }
            )
        } else {
            filtered.sortedByDescending { it.createTime.orEmpty() }
        }
        val offset = ((page.toLong() - 1L) * size).coerceAtMost(Int.MAX_VALUE.toLong()).toInt()
        return sorted.drop(offset).take(size)
    }

    fun allActions(prefix: String, query: String = ""): List<ActionRecord> =
        actions(prefix, query, page = 1, size = Int.MAX_VALUE)
            .let { records ->
                if (prefix == "habit") records.sortedWith(::compareHabitIndex) else records
            }

    fun searchActions(
        type: String? = null,
        category: String? = null,
        state: String? = null,
        startDate: String? = null,
        endDate: String? = null,
        query: String = ""
    ): List<ActionRecord> {
        val searchText = query.trim()
        val labelSearch = searchText.startsWith("#")
        val term = if (labelSearch) searchText.drop(1) else searchText
        return effectiveActionExports().values
            .map { it.record }
            .filter { matchesActionSearchType(it.type, type) }
            .filter { category.isNullOrBlank() || it.category == category }
            .filter { state.isNullOrBlank() || it.state == state }
            .filter { startDate.isNullOrBlank() || it.start.orEmpty().startsWith(startDate) }
            .filter { endDate.isNullOrBlank() || it.end.orEmpty().startsWith(endDate) }
            .filter {
                term.isBlank() || if (labelSearch) {
                    it.labels.orEmpty().contains(term, ignoreCase = true)
                } else {
                    it.name.contains(term, ignoreCase = true)
                }
            }
            .sortedWith(
                compareByDescending<ActionRecord> { it.start.orEmpty() }
                    .thenByDescending { it.createTime.orEmpty() }
            )
    }

    fun actionSearchCategories(type: String? = null): List<String> =
        effectiveActionExports().values
            .map { it.record }
            .filter { matchesActionSearchType(it.type, type) }
            .mapNotNull { it.category?.takeIf(String::isNotBlank) }
            .distinct()
            .sorted()

    fun actionSearchStates(type: String? = null): List<String> =
        effectiveActionExports().values
            .map { it.record }
            .filter { matchesActionSearchType(it.type, type) }
            .mapNotNull { it.state.takeIf(String::isNotBlank) }
            .distinct()
            .sorted()

    private fun matchesActionSearchType(actionType: String, selectedType: String?): Boolean =
        if (selectedType.isNullOrBlank()) {
            actionType != "timer" && actionType != "habit"
        } else {
            actionType == selectedType
        }

    fun timerDailyStatistics(): List<TimerDailyStatistic> {
        val totals = mutableMapOf<String, LongArray>()
        effectiveActionExports().values
            .filter { it.record.isTimerRule() }
            .flatMap { export -> export.checklists }
            .forEach { checklist ->
                val date = checklist.createTime?.take(10)?.takeIf(String::isNotBlank) ?: return@forEach
                val totalsForDay = totals.getOrPut(date) { longArrayOf(0, 0) }
                when (checklist.content) {
                    "work" -> totalsForDay[0] += checklist.current
                    "break" -> totalsForDay[1] += checklist.current
                }
            }
        return totals.map { (date, values) ->
            TimerDailyStatistic(date, values[0], values[1])
        }.sortedByDescending { it.date }
    }

    fun allHabitExports(query: String = ""): List<ActionExport> =
        effectiveActionExports().values
            .filter { it.record.type == "habit" }
            .filter { query.isBlank() || it.record.name.contains(query.trim(), ignoreCase = true) }
            .sortedWith { left, right -> compareHabitIndex(left.record, right.record) }

    private fun compareHabitIndex(left: ActionRecord, right: ActionRecord): Int {
        val leftIndex = left.index?.trim().orEmpty()
        val rightIndex = right.index?.trim().orEmpty()
        if (leftIndex.isBlank()) {
            return if (rightIndex.isBlank()) left.name.compareTo(right.name, ignoreCase = true) else 1
        }
        if (rightIndex.isBlank()) return -1

        val numericComparison = leftIndex.toBigIntegerOrNull()?.let { leftNumber ->
            rightIndex.toBigIntegerOrNull()?.let(leftNumber::compareTo)
        }
        if (numericComparison != null && numericComparison != 0) return numericComparison
        return leftIndex.compareTo(rightIndex, ignoreCase = true)
            .takeIf { it != 0 }
            ?: left.name.compareTo(right.name, ignoreCase = true)
    }

    fun actionCandidates(name: String): List<ActionRecord> =
        effectiveActionExports().values
            .map { it.record }
            .filter { it.type == "record" || it.type == "book" }
            .filter { it.name.contains(name, ignoreCase = true) }
            .sortedByDescending { it.createTime.orEmpty() }
            .take(10)

    fun searchActionReferences(name: String, excludedActionId: String): List<ActionRecord> =
        effectiveActionExports().values
            .map { it.record }
            .filter { it.id != excludedActionId }
            .filter { it.name.contains(name, ignoreCase = true) }
            .sortedWith(
                compareBy<ActionRecord> { it.name.lowercase() }
                    .thenBy { it.type }
                    .thenByDescending { it.createTime.orEmpty() }
            )
            .take(15)

    fun actionReferenceNames(refs: String?): Map<String, String> {
        val actions = effectiveActionExports()
        return refs.orEmpty()
            .split(";")
            .map(String::trim)
            .filter { it.startsWith("action:") }
            .map { it.substringAfter("action:").trim() }
            .filter(String::isNotBlank)
            .distinct()
            .mapNotNull { id -> actions[id]?.record?.name?.let { id to it } }
            .toMap()
    }

    fun actionCategories(): List<String> =
        actionTypes().types.filter { it.type == "category" }.map { it.name }.distinct().sorted()

    fun actionLabels(): List<String> =
        actionTypes().types.filter { it.type == "label" }.map { it.name }.distinct().sorted()

    fun actionTypes(): ActionTypeResponse {
        val types = readRows(readableDatabase, "SELECT * FROM $TABLE_ACTION_TYPES ORDER BY id") {
            ActionTypeRecord(
                id = it.string("id"),
                name = it.string("name"),
                type = it.string("type"),
                createTime = it.nullableString("create_time")
            )
        }
        return ActionTypeResponse(types = types)
    }

    fun actionDetails(actionId: String): ActionExport? = effectiveActionExports()[actionId]

    fun actionsStartingOn(date: String): List<ActionRecord> =
        effectiveActionExports().values.map { it.record }
            .filter { it.start.orEmpty().startsWith(date) }
            .sortedBy { it.start.orEmpty() }

    fun actionsStartingOn(date: String, type: String): List<ActionRecord> =
        actionsStartingOn(date).filter { it.type == type }

    fun randomActions(type: String, state: String, limit: Int): List<ActionRecord> {
        require(limit > 0) { "limit must be positive" }
        return effectiveActionExports().values.map { it.record }
            .filter { it.type == type && it.state == state }
            .shuffled()
            .take(limit)
    }

    fun saveCommand(command: CommandRecord) {
        markCommandDirty(command)
    }

    fun markCommandDirty(command: CommandRecord) {
        val id = command.id ?: throw IOException("命令缺少 ID")
        enqueueChange(
            PendingChange(
                id = 0,
                entity = ENTITY_COMMAND,
                entityId = id,
                operation = OP_SAVE,
                command = command
            )
        )
    }

    fun deleteCommand(id: String) {
        markCommandDeleted(id)
    }

    fun markCommandDeleted(id: String) {
        enqueueChange(PendingChange(0, ENTITY_COMMAND, id, OP_DELETE))
    }

    fun saveAction(action: ActionRecord) {
        markActionDirty(action)
    }

    fun cacheHabitRecord(habit: HabitRecord) {
        val db = writableDatabase
        db.transaction {
            val current = readBaseActionExport(this, habit.action.id)
            replaceActionExport(
                this,
                ActionExport(
                    record = habit.action,
                    comments = current?.comments.orEmpty(),
                    checklists = habit.checkLists,
                    habit = habit.habit
                )
            )
        }
    }

    fun deleteAction(actionId: String) {
        enqueueChange(PendingChange(0, ENTITY_ACTION, actionId, OP_DELETE))
    }

    fun markHabitDeleted(actionId: String) {
        val action = actionDetails(actionId)?.record
            ?: throw IOException("本地找不到习惯：$actionId")
        enqueueChange(
            PendingChange(0, ENTITY_ACTION, actionId, OP_HABIT_DELETE, action = action)
        )
    }

    fun markHabitDirty(habit: HabitRecord) {
        val now = currentDateTime()
        val prepared = habit.copy(
            action = habit.action.copy(createTime = habit.action.createTime ?: now),
            habit = habit.habit.copy(
                id = habit.habit.id ?: habit.action.id,
                actionId = habit.habit.actionId ?: habit.action.id,
                createTime = habit.habit.createTime ?: now
            )
        )
        enqueueChange(
            PendingChange(
                id = 0,
                entity = ENTITY_ACTION,
                entityId = prepared.action.id,
                operation = OP_HABIT_SAVE,
                action = prepared.action,
                habit = prepared.habit,
                checklists = prepared.checkLists
            )
        )
    }

    fun markHabitValueDirty(actionId: String, value: Int): ActionCheckList {
        val current = actionDetails(actionId) ?: throw IOException("本地找不到习惯：$actionId")
        val habit = current.habit ?: throw IOException("本地找不到习惯定义：$actionId")
        val createTime = currentDateTime()
        val today = createTime.take(10)
        val existingToday = current.checklists.firstOrNull { it.createTime?.take(10) == today }
        val id = "$actionId:$today".md5()
        val checklist = ActionCheckList(
            id = id,
            actionId = actionId,
            content = "${habit.freqNum ?: 1}-${habit.freqDen ?: 1}",
            first = 0,
            last = 0,
            current = value,
            createTime = existingToday?.createTime ?: createTime,
            updateTime = createTime
        )
        enqueueChange(
            PendingChange(
                id = 0,
                entity = ENTITY_ACTION,
                entityId = actionId,
                operation = OP_HABIT_VALUE,
                action = current.record,
                checklist = checklist
            )
        )
        return checklist
    }

    fun markActionDirty(action: ActionRecord) {
        val prepared = action.copy(createTime = action.createTime ?: currentDateTime())
        enqueueChange(
            PendingChange(
                id = 0,
                entity = ENTITY_ACTION,
                entityId = prepared.id,
                operation = OP_SAVE,
                action = prepared
            )
        )
    }

    fun saveActionComment(actionId: String, comment: ActionComment) {
        markActionCommentDirty(actionId, comment)
    }

    fun markActionCommentDirty(actionId: String, comment: ActionComment) {
        val action = actionDetails(actionId)?.record ?: throw IOException("本地找不到行动记录：$actionId")
        val prepared = comment.copy(
            id = comment.id.ifBlank { java.util.UUID.randomUUID().toString().replace("-", "") },
            actionId = actionId,
            createTime = comment.createTime ?: currentDateTime()
        )
        enqueueChange(
            PendingChange(
                id = 0,
                entity = ENTITY_ACTION,
                entityId = actionId,
                operation = OP_COMMENT,
                targetId = prepared.id,
                action = action,
                comments = listOf(prepared)
            )
        )
    }

    fun saveActionChecklist(actionId: String, checklist: ActionCheckList) {
        markActionChecklistDirty(actionId, checklist)
    }

    fun markActionChecklistDirty(actionId: String, checklist: ActionCheckList) {
        val action = actionDetails(actionId)?.record ?: throw IOException("本地找不到行动记录：$actionId")
        val prepared = checklist.copy(
            id = checklist.id.ifBlank { java.util.UUID.randomUUID().toString().replace("-", "") },
            actionId = actionId,
            createTime = checklist.createTime ?: currentDateTime()
        )
        enqueueChange(
            PendingChange(
                id = 0,
                entity = ENTITY_ACTION,
                entityId = actionId,
                operation = OP_CHECKLIST_SAVE,
                targetId = prepared.id,
                action = action,
                checklist = prepared,
                checklists = listOf(prepared)
            )
        )
    }

    fun deleteActionChecklist(id: String) {
        markActionChecklistDeleted(id)
    }

    fun markActionChecklistDeleted(id: String): String {
        val export = effectiveActionExports().values.firstOrNull { item ->
            item.checklists.any { it.id == id }
        } ?: throw IOException("本地找不到 Checklist：$id")
        enqueueChange(
            PendingChange(
                id = 0,
                entity = ENTITY_ACTION,
                entityId = export.record.id,
                operation = OP_CHECKLIST_DELETE,
                targetId = id,
                action = export.record
            )
        )
        return export.record.id
    }

    fun pendingChanges(): List<PendingChange> = readPendingChanges(readableDatabase)

    fun pendingChangeCount(): Int =
        readableDatabase.rawQuery("SELECT COUNT(*) FROM $TABLE_PENDING", null).use { cursor ->
            if (cursor.moveToFirst()) cursor.getInt(0) else 0
        }

    fun clearLocalData() {
        val db = writableDatabase
        db.transaction {
            clearAllData(this)
        }
    }

    fun completePendingChange(
        change: PendingChange,
        savedRecommendation: RecommendRecord? = null
    ) {
        val db = writableDatabase
        db.transaction {
            when (change.entity) {
                ENTITY_ACTION -> completeActionChange(this, change)
                ENTITY_COMMAND -> when (change.operation) {
                    OP_DELETE -> delete(TABLE_COMMANDS, "id = ?", arrayOf(change.entityId))
                    OP_SAVE -> change.command?.let { upsertCommand(this, it) }
                }
                ENTITY_PHOTO_ALBUM -> change.photoAlbum?.let { upsertPhotoAlbum(this, it) }
                ENTITY_PHOTO -> change.photo?.let { upsertPhoto(this, it) }
                ENTITY_RECOMMENDATION -> when (change.operation) {
                    OP_SAVE -> upsertRecommendation(
                        this,
                        savedRecommendation ?: change.recommendation
                        ?: throw IOException("推荐记录缺少数据：${change.entityId}")
                    )
                    OP_DELETE -> delete(TABLE_RECOMMENDATIONS, "data_id = ?", arrayOf(change.entityId))
                }
                else -> throw IOException("未知的待同步数据类型：${change.entity}")
            }
            deletePendingDetails(this, change.id)
            delete(TABLE_PENDING, "id = ?", arrayOf(change.id.toString()))
        }
    }

    fun actionStatistics(year: String, state: String, category: String): ActionStatistics {
        if (year.isNotBlank()) {
            val parsedYear = year.toIntOrNull()
            require(parsedYear != null && parsedYear in 2019..java.time.LocalDate.now().year) {
                "无效年份：$year"
            }
        }
        val actions = effectiveActionExports().values.map { it.record }.filter { action ->
            (year.isBlank() || (action.start ?: action.createTime).orEmpty().startsWith(year)) &&
                (state.isBlank() || action.state == state) &&
                (category.isBlank() || action.category == category)
        }
        fun counts(values: List<String?>): List<ActionDimensionCount> =
            values.map { it?.takeIf(String::isNotBlank) ?: "未分类" }
                .groupingBy { it }
                .eachCount()
                .map { ActionDimensionCount(it.key, it.value) }
                .sortedBy { it.name }

        fun options(values: List<String?>): List<String> =
            values.filterNotNull().filter(String::isNotBlank).distinct().sorted()

        return ActionStatistics(
            total = actions.size,
            statusCounts = counts(actions.map { it.state }),
            categoryCounts = counts(actions.map { it.category }),
            typeCounts = counts(actions.map { it.type }),
            statusOptions = options(effectiveActionExports().values.map { it.record.state }),
            categoryOptions = options(effectiveActionExports().values.map { it.record.category })
        )
    }

    fun actionCount(): Int = effectiveActionExports().size

    fun noteCount(): Int =
        readableDatabase.rawQuery("SELECT COUNT(*) FROM $TABLE_NOTES", null).use { cursor ->
            if (cursor.moveToFirst()) cursor.getInt(0) else 0
        }

    fun commandCount(): Int = effectiveCommands().size

    fun lastSyncedAt(): String? = lastSyncedAt("actions")

    fun lastSyncedAt(dataset: String): String? =
        readableDatabase.rawQuery(
            "SELECT synced_at FROM $TABLE_SYNC WHERE dataset = ?",
            arrayOf(dataset)
        ).use { cursor -> if (cursor.moveToFirst()) cursor.nullableString("synced_at") else null }

    private fun effectiveActionExports(): MutableMap<String, ActionExport> {
        val db = readableDatabase
        val exports = readBaseActionExports(db)
        readPendingChanges(db).forEach { change ->
            if (change.entity != ENTITY_ACTION) return@forEach
            if (change.operation == OP_DELETE || change.operation == OP_HABIT_DELETE) {
                exports.remove(change.entityId)
                return@forEach
            }
            val record = change.action ?: return@forEach
            val current = exports[change.entityId] ?: ActionExport(record)
            var updated = current.copy(record = record)
            when (change.operation) {
                OP_HABIT_SAVE -> updated = updated.copy(
                    habit = change.habit,
                    checklists = change.checklists
                )
                OP_COMMENT -> updated = updated.copy(
                    comments = (updated.comments.filterNot { old ->
                        change.comments.any { it.id == old.id }
                    } + change.comments)
                )
                OP_CHECKLIST_SAVE, OP_HABIT_VALUE -> change.checklist?.let { checklist ->
                    updated = updated.copy(
                        checklists = updated.checklists.filterNot { it.id == checklist.id } + checklist
                    )
                }
                OP_CHECKLIST_DELETE -> updated = updated.copy(
                    checklists = updated.checklists.filterNot { it.id == change.targetId }
                )
            }
            exports[change.entityId] = updated
        }
        return exports
    }

    private fun effectiveCommands(): List<CommandRecord> {
        val commands = readCommands(readableDatabase).associateBy { it.id }.toMutableMap()
        pendingChanges().filter { it.entity == ENTITY_COMMAND }.forEach { change ->
            if (change.operation == OP_DELETE) commands.remove(change.entityId)
            else change.command?.let { commands[change.entityId] = it }
        }
        return commands.values.toList()
    }

    private fun effectivePhotoAlbums(): List<PhotoAlbum> {
        val albums = readPhotoAlbums(readableDatabase).associateBy { it.id }.toMutableMap()
        pendingChanges().filter { it.entity == ENTITY_PHOTO_ALBUM }.forEach { change ->
            change.photoAlbum?.let { albums[change.entityId] = it }
        }
        return albums.values.toList()
    }

    private fun effectivePhotos(): List<PhotoRecord> {
        val photos = readPhotos(readableDatabase).associateBy { it.id }.toMutableMap()
        pendingChanges().filter { it.entity == ENTITY_PHOTO }.forEach { change ->
            change.photo?.let { photos[change.entityId] = it }
        }
        return photos.values.toList()
    }

    private fun readBaseActionExports(db: SQLiteDatabase): MutableMap<String, ActionExport> {
        val comments = readActionComments(db).groupBy { it.actionId }
        val checklists = readActionChecklists(db).groupBy { it.actionId }
        val habits = readHabits(db).associateBy { it.actionId }
        return readActionRecords(db).associate { record ->
            record.id to ActionExport(
                record = record,
                comments = comments[record.id].orEmpty(),
                checklists = checklists[record.id].orEmpty(),
                habit = habits[record.id]
            )
        }.toMutableMap()
    }

    private fun readBaseActionExport(db: SQLiteDatabase, id: String): ActionExport? =
        readActionRecord(db, TABLE_ACTIONS, "id", id)?.let { record ->
            ActionExport(
                record = record,
                comments = readActionComments(db, record.id),
                checklists = readActionChecklists(db, record.id),
                habit = readHabit(db, record.id)
            )
        }

    private fun readActionRecords(db: SQLiteDatabase): List<ActionRecord> =
        readRows(db, "SELECT * FROM $TABLE_ACTIONS") { it.actionRecord() }

    private fun readActionRecord(
        db: SQLiteDatabase,
        table: String,
        keyColumn: String,
        key: String
    ): ActionRecord? =
        readOne(db, "SELECT * FROM $table WHERE $keyColumn = ?", arrayOf(key)) { it.actionRecord() }

    private fun readActionComments(db: SQLiteDatabase, actionId: String? = null): List<ActionComment> {
        val sql = if (actionId == null) {
            "SELECT * FROM $TABLE_COMMENTS"
        } else {
            "SELECT * FROM $TABLE_COMMENTS WHERE action_id = ?"
        }
        val args = if (actionId == null) emptyArray() else arrayOf(actionId)
        return readRows(db, sql, args) { it.actionComment() }
    }

    private fun readActionChecklists(db: SQLiteDatabase, actionId: String? = null): List<ActionCheckList> {
        val sql = if (actionId == null) {
            "SELECT * FROM $TABLE_CHECKLISTS"
        } else {
            "SELECT * FROM $TABLE_CHECKLISTS WHERE action_id = ?"
        }
        val args = if (actionId == null) emptyArray() else arrayOf(actionId)
        return readRows(db, sql, args) { it.actionCheckList() }
    }

    private fun readHabits(db: SQLiteDatabase): List<HabitDefinition> =
        readRows(db, "SELECT * FROM $TABLE_HABITS") { it.habit() }

    private fun readHabit(db: SQLiteDatabase, actionId: String): HabitDefinition? =
        readOne(db, "SELECT * FROM $TABLE_HABITS WHERE action_id = ?", arrayOf(actionId)) { it.habit() }

    private fun readCommands(db: SQLiteDatabase): List<CommandRecord> =
        readRows(db, "SELECT * FROM $TABLE_COMMANDS") { cursor ->
            cursor.command(readCommandTags(db, TABLE_COMMAND_TAGS, "command_id", cursor.string("id")))
        }

    private fun readCommandTags(
        db: SQLiteDatabase,
        table: String,
        ownerColumn: String,
        ownerId: String
    ): List<String> =
        readRows(
            db,
            "SELECT tag FROM $table WHERE $ownerColumn = ? ORDER BY position",
            arrayOf(ownerId)
        ) { it.string("tag") }

    private fun readPhotoAlbums(db: SQLiteDatabase): List<PhotoAlbum> =
        readRows(db, "SELECT * FROM $TABLE_PHOTO_ALBUMS") { it.photoAlbum() }

    private fun readPhotos(db: SQLiteDatabase): List<PhotoRecord> =
        readRows(db, "SELECT * FROM $TABLE_PHOTOS") { it.photo() }

    private fun readRecommendations(db: SQLiteDatabase): List<RecommendRecord> =
        readRows(db, "SELECT * FROM $TABLE_RECOMMENDATIONS") { it.recommendation() }

    private fun readPendingChanges(db: SQLiteDatabase): List<PendingChange> =
        readRows(db, "SELECT * FROM $TABLE_PENDING ORDER BY id") { cursor ->
            val id = cursor.getLong(cursor.getColumnIndexOrThrow("id"))
            val entity = cursor.string("entity")
            val change = PendingChange(
                id = id,
                entity = entity,
                entityId = cursor.string("entity_id"),
                operation = cursor.string("operation"),
                targetId = cursor.nullableString("target_id")
            )
            when (entity) {
                ENTITY_ACTION -> change.copy(
                    action = readActionRecord(db, TABLE_PENDING_ACTIONS, "pending_id", id.toString()),
                    habit = readOne(
                        db, "SELECT * FROM $TABLE_PENDING_HABITS WHERE pending_id = ?",
                        arrayOf(id.toString())
                    ) { it.habit() },
                    comments = readRows(
                        db, "SELECT * FROM $TABLE_PENDING_COMMENTS WHERE pending_id = ?",
                        arrayOf(id.toString())
                    ) { it.actionComment() },
                    checklist = readOne(
                        db, "SELECT * FROM $TABLE_PENDING_CHECKLISTS WHERE pending_id = ? ORDER BY id LIMIT 1",
                        arrayOf(id.toString())
                    ) { it.actionCheckList() },
                    checklists = readRows(
                        db, "SELECT * FROM $TABLE_PENDING_CHECKLISTS WHERE pending_id = ? ORDER BY id",
                        arrayOf(id.toString())
                    ) { it.actionCheckList() }
                )
                ENTITY_COMMAND -> change.copy(
                    command = readOne(
                        db, "SELECT * FROM $TABLE_PENDING_COMMANDS WHERE pending_id = ?",
                        arrayOf(id.toString())
                    ) { cursor ->
                        cursor.command(readCommandTags(db, TABLE_PENDING_COMMAND_TAGS, "pending_id", id.toString()))
                    }
                )
                ENTITY_PHOTO_ALBUM -> change.copy(
                    photoAlbum = readOne(
                        db, "SELECT * FROM $TABLE_PENDING_PHOTO_ALBUMS WHERE pending_id = ?",
                        arrayOf(id.toString())
                    ) { it.photoAlbum() }
                )
                ENTITY_PHOTO -> change.copy(
                    photo = readOne(
                        db, "SELECT * FROM $TABLE_PENDING_PHOTOS WHERE pending_id = ?",
                        arrayOf(id.toString())
                    ) { it.photo() }
                )
                ENTITY_RECOMMENDATION -> change.copy(
                    recommendation = readOne(
                        db, "SELECT * FROM $TABLE_PENDING_RECOMMENDATIONS WHERE pending_id = ?",
                        arrayOf(id.toString())
                    ) { it.recommendation() }
                )
                else -> throw IOException("未知的待同步数据类型：$entity")
            }
        }

    private fun enqueueChange(change: PendingChange) {
        val db = writableDatabase
        db.transaction {
            val metadata = ContentValues().apply {
                put("entity", change.entity)
                put("entity_id", change.entityId)
                put("operation", change.operation)
                put("target_id", change.targetId)
            }
            val id = insertOrThrow(TABLE_PENDING, metadata)
            when (change.entity) {
                ENTITY_ACTION -> {
                    change.action?.let { upsertPendingAction(this, id, it) }
                    change.habit?.let { upsertPendingHabit(this, id, it, change.entityId) }
                    change.comments.forEach { upsertPendingComment(this, id, it) }
                    val checklists = if (change.checklists.isNotEmpty()) change.checklists
                    else listOfNotNull(change.checklist)
                    checklists.forEach { upsertPendingChecklist(this, id, it) }
                }
                ENTITY_COMMAND -> change.command?.let { upsertPendingCommand(this, id, it) }
                ENTITY_PHOTO_ALBUM -> change.photoAlbum?.let { upsertPendingPhotoAlbum(this, id, it) }
                ENTITY_PHOTO -> change.photo?.let { upsertPendingPhoto(this, id, it) }
                ENTITY_RECOMMENDATION -> change.recommendation?.let {
                    upsertPendingRecommendation(this, id, it)
                }
                else -> throw IOException("未知的待同步数据类型：${change.entity}")
            }
        }
    }

    private fun completeActionChange(db: SQLiteDatabase, change: PendingChange) {
        when (change.operation) {
            OP_DELETE, OP_HABIT_DELETE -> deleteAction(db, change.entityId)
            OP_SAVE -> change.action?.let { upsertActionRecord(db, it) }
            OP_HABIT_SAVE -> {
                change.action?.let { upsertActionRecord(db, it) }
                change.habit?.let { upsertHabit(db, it, change.entityId) }
                delete(TABLE_CHECKLISTS, "action_id = ?", arrayOf(change.entityId))
                change.checklists.forEach { upsertActionCheckList(db, it) }
            }
            OP_HABIT_VALUE -> {
                change.action?.let { upsertActionRecord(db, it) }
                change.checklist?.let { upsertActionCheckList(db, it) }
            }
            OP_COMMENT -> {
                change.action?.let { upsertActionRecord(db, it) }
                change.comments.forEach { upsertActionComment(db, it) }
            }
            OP_CHECKLIST_SAVE -> {
                change.action?.let { upsertActionRecord(db, it) }
                change.checklist?.let { upsertActionCheckList(db, it) }
            }
            OP_CHECKLIST_DELETE -> {
                change.action?.let { upsertActionRecord(db, it) }
                val targetId = change.targetId ?: throw IOException("待删除 Checklist 缺少 ID")
                delete(TABLE_CHECKLISTS, "id = ?", arrayOf(targetId))
            }
            else -> throw IOException("未知的行动修改：${change.operation}")
        }
    }

    private fun deletePendingDetails(db: SQLiteDatabase, pendingId: Long) {
        listOf(
            TABLE_PENDING_ACTIONS,
            TABLE_PENDING_HABITS,
            TABLE_PENDING_COMMENTS,
            TABLE_PENDING_CHECKLISTS,
            TABLE_PENDING_COMMANDS,
            TABLE_PENDING_COMMAND_TAGS,
            TABLE_PENDING_PHOTO_ALBUMS,
            TABLE_PENDING_PHOTOS,
            TABLE_PENDING_RECOMMENDATIONS
        ).forEach { table -> delete(db, table, "pending_id = ?", arrayOf(pendingId.toString())) }
    }

    private fun clearSyncedData(db: SQLiteDatabase) {
        clearActions(db)
        delete(TABLE_COMMANDS, null, null)
        delete(TABLE_COMMAND_TAGS, null, null)
        delete(TABLE_RECOMMENDATIONS, null, null)
        delete(TABLE_PHOTO_ALBUMS, null, null)
        delete(TABLE_PHOTOS, null, null)
        delete(TABLE_SMART_ALBUMS, null, null)
        delete(TABLE_ACTION_TYPES, null, null)
        delete(TABLE_SYNC, null, null)
    }

    private fun clearAllData(db: SQLiteDatabase) {
        clearSyncedData(db)
        delete(TABLE_NOTES, null, null)
        delete(TABLE_PENDING, null, null)
        delete(TABLE_PENDING_ACTIONS, null, null)
        delete(TABLE_PENDING_HABITS, null, null)
        delete(TABLE_PENDING_COMMENTS, null, null)
        delete(TABLE_PENDING_CHECKLISTS, null, null)
        delete(TABLE_PENDING_COMMANDS, null, null)
        delete(TABLE_PENDING_COMMAND_TAGS, null, null)
        delete(TABLE_PENDING_PHOTO_ALBUMS, null, null)
        delete(TABLE_PENDING_PHOTOS, null, null)
        delete(TABLE_PENDING_RECOMMENDATIONS, null, null)
    }

    private fun clearActions(db: SQLiteDatabase) {
        delete(TABLE_ACTIONS, null, null)
        delete(TABLE_COMMENTS, null, null)
        delete(TABLE_CHECKLISTS, null, null)
        delete(TABLE_HABITS, null, null)
    }

    private fun replaceActionExport(db: SQLiteDatabase, export: ActionExport) {
        upsertActionRecord(db, export.record)
        delete(TABLE_COMMENTS, "action_id = ?", arrayOf(export.record.id))
        export.comments.forEach { upsertActionComment(db, it) }
        delete(TABLE_CHECKLISTS, "action_id = ?", arrayOf(export.record.id))
        export.checklists.forEach { upsertActionCheckList(db, it) }
        delete(TABLE_HABITS, "action_id = ?", arrayOf(export.record.id))
        export.habit?.let { upsertHabit(db, it, export.record.id) }
    }

    private fun upsertActionRecord(db: SQLiteDatabase, action: ActionRecord) {
        val values = ContentValues().apply {
            put("id", action.id)
            put("name", action.name)
            put("icon", action.icon)
            put("action_index", action.index)
            put("device", action.device)
            put("type", action.type)
            put("category", action.category)
            put("state", action.state)
            put("start", action.start)
            put("end", action.end)
            put("duration", action.duration)
            put("rating", action.rating)
            put("labels", action.labels)
            put("refs", action.refs)
            put("remark", action.remark)
            put("create_time", action.createTime)
            put("update_time", action.updateTime)
        }
        upsert(db, TABLE_ACTIONS, values)
    }

    private fun upsertActionComment(db: SQLiteDatabase, comment: ActionComment) {
        val values = ContentValues().apply {
            put("id", comment.id)
            put("action_id", comment.actionId)
            put("content", comment.content)
            put("create_time", comment.createTime)
            put("update_time", comment.updateTime)
        }
        upsert(db, TABLE_COMMENTS, values)
    }

    private fun upsertActionCheckList(db: SQLiteDatabase, checklist: ActionCheckList) {
        val values = ContentValues().apply {
            put("id", checklist.id)
            put("action_id", checklist.actionId)
            put("content", checklist.content)
            put("first_value", checklist.first)
            put("last_value", checklist.last)
            put("current_value", checklist.current)
            put("create_time", checklist.createTime)
            put("update_time", checklist.updateTime)
        }
        upsert(db, TABLE_CHECKLISTS, values)
    }

    private fun upsertHabit(db: SQLiteDatabase, habit: HabitDefinition, actionId: String) {
        val values = ContentValues().apply {
            put("id", habit.id ?: actionId)
            put("action_id", habit.actionId ?: actionId)
            put("category", habit.category)
            put("note", habit.note)
            put("unit", habit.unit)
            put("freq_num", habit.freqNum)
            put("freq_den", habit.freqDen)
            put("question", habit.question)
            put("target_value", habit.targetValue)
            put("target_type", habit.targetType)
            put("create_time", habit.createTime)
            put("update_time", habit.updateTime)
        }
        upsert(db, TABLE_HABITS, values)
    }

    private fun upsertCommand(db: SQLiteDatabase, command: CommandRecord) {
        val id = command.id ?: throw IOException("命令缺少 ID")
        val values = ContentValues().apply {
            put("id", id)
            put("cmd", command.cmd)
            put("alias", command.alias)
            put("remark", command.remark)
            put("frequency", command.frequency)
            put("create_time", command.createTime)
            put("update_time", command.updateTime)
        }
        upsert(db, TABLE_COMMANDS, values)
        delete(db, TABLE_COMMAND_TAGS, "command_id = ?", arrayOf(id))
        command.tags.orEmpty().forEachIndexed { index, tag ->
            insertOrThrow(
                db,
                TABLE_COMMAND_TAGS,
                ContentValues().apply {
                    put("command_id", id)
                    put("position", index)
                    put("tag", tag)
                }
            )
        }
    }

    private fun upsertRecommendation(db: SQLiteDatabase, recommendation: RecommendRecord) {
        val values = ContentValues().apply {
            put("id", recommendation.id)
            put("data_id", recommendation.dataId)
            put("table_name", recommendation.table)
            put("create_time", recommendation.createTime)
            put("update_time", recommendation.updateTime)
        }
        upsert(db, TABLE_RECOMMENDATIONS, values)
    }

    private fun upsertPhotoAlbum(db: SQLiteDatabase, album: PhotoAlbum) {
        val values = ContentValues().apply {
            put("id", album.id)
            put("name", album.name)
            put("type", album.type)
            put("source_roots", album.sourceRoots)
            put("recursive", if (album.recursive) 1 else 0)
            put("cover_photo_id", album.coverPhotoId)
            put("status", album.status)
            put("create_time", album.createTime)
            put("update_time", album.updateTime)
        }
        upsert(db, TABLE_PHOTO_ALBUMS, values)
    }

    private fun upsertPhoto(db: SQLiteDatabase, photo: PhotoRecord) {
        val values = ContentValues().apply {
            put("id", photo.id)
            put("album_id", photo.albumId)
            put("file_name", photo.fileName)
            put("relative_path", photo.relativePath)
            put("source_path", photo.sourcePath)
            put("mime_type", photo.mimeType)
            put("sha256", photo.sha256)
            put("size", photo.size)
            put("width", photo.width)
            put("height", photo.height)
            put("taken_at", photo.takenAt)
            put("metadata_status", photo.metadataStatus)
            put("metadata_json", photo.metadataJson)
            put("status", photo.status)
            put("trashed_at", photo.trashedAt)
            put("create_time", photo.createTime)
            put("update_time", photo.updateTime)
        }
        upsert(db, TABLE_PHOTOS, values)
    }

    private fun upsertSmartAlbum(db: SQLiteDatabase, album: SmartAlbum) {
        val values = ContentValues().apply {
            put("id", album.id)
            put("name", album.name)
            put("match_type", album.matchType)
            put("rules_json", album.rulesJson)
            put("enabled", if (album.enabled) 1 else 0)
            put("create_time", album.createTime)
            put("update_time", album.updateTime)
        }
        upsert(db, TABLE_SMART_ALBUMS, values)
    }

    private fun replaceTypes(db: SQLiteDatabase, response: ActionTypeResponse) {
        delete(db, TABLE_ACTION_TYPES, null, null)
        response.types.forEach { type ->
            val values = ContentValues().apply {
                put("id", type.id)
                put("name", type.name)
                put("type", type.type)
                put("create_time", type.createTime)
            }
            insertOrThrow(db, TABLE_ACTION_TYPES, values)
        }
    }

    private fun upsertPendingAction(db: SQLiteDatabase, pendingId: Long, action: ActionRecord) {
        val values = actionValues(action).apply {
            remove("id")
            put("pending_id", pendingId)
            put("action_id", action.id)
        }
        upsert(db, TABLE_PENDING_ACTIONS, values)
    }

    private fun upsertPendingHabit(
        db: SQLiteDatabase,
        pendingId: Long,
        habit: HabitDefinition,
        actionId: String
    ) {
        val values = habitValues(habit, actionId).apply { put("pending_id", pendingId) }
        upsert(db, TABLE_PENDING_HABITS, values)
    }

    private fun upsertPendingComment(db: SQLiteDatabase, pendingId: Long, comment: ActionComment) {
        val values = ContentValues().apply {
            put("pending_id", pendingId)
            put("id", comment.id)
            put("action_id", comment.actionId)
            put("content", comment.content)
            put("create_time", comment.createTime)
            put("update_time", comment.updateTime)
        }
        insertOrThrow(db, TABLE_PENDING_COMMENTS, values)
    }

    private fun upsertPendingChecklist(db: SQLiteDatabase, pendingId: Long, checklist: ActionCheckList) {
        val values = ContentValues().apply {
            put("pending_id", pendingId)
            put("id", checklist.id)
            put("action_id", checklist.actionId)
            put("content", checklist.content)
            put("first_value", checklist.first)
            put("last_value", checklist.last)
            put("current_value", checklist.current)
            put("create_time", checklist.createTime)
            put("update_time", checklist.updateTime)
        }
        insertOrThrow(db, TABLE_PENDING_CHECKLISTS, values)
    }

    private fun upsertPendingCommand(db: SQLiteDatabase, pendingId: Long, command: CommandRecord) {
        val values = commandValues(command).apply { put("pending_id", pendingId) }
        upsert(db, TABLE_PENDING_COMMANDS, values)
        command.tags.orEmpty().forEachIndexed { index, tag ->
            insertOrThrow(
                db,
                TABLE_PENDING_COMMAND_TAGS,
                ContentValues().apply {
                    put("pending_id", pendingId)
                    put("position", index)
                    put("tag", tag)
                }
            )
        }
    }

    private fun upsertPendingPhotoAlbum(db: SQLiteDatabase, pendingId: Long, album: PhotoAlbum) {
        val values = photoAlbumValues(album).apply { put("pending_id", pendingId) }
        upsert(db, TABLE_PENDING_PHOTO_ALBUMS, values)
    }

    private fun upsertPendingPhoto(db: SQLiteDatabase, pendingId: Long, photo: PhotoRecord) {
        val values = photoValues(photo).apply { put("pending_id", pendingId) }
        upsert(db, TABLE_PENDING_PHOTOS, values)
    }

    private fun upsertPendingRecommendation(
        db: SQLiteDatabase,
        pendingId: Long,
        recommendation: RecommendRecord
    ) {
        val values = recommendationValues(recommendation).apply { put("pending_id", pendingId) }
        upsert(db, TABLE_PENDING_RECOMMENDATIONS, values)
    }

    private fun actionValues(action: ActionRecord) = ContentValues().apply {
        put("id", action.id)
        put("name", action.name)
        put("icon", action.icon)
        put("action_index", action.index)
        put("device", action.device)
        put("type", action.type)
        put("category", action.category)
        put("state", action.state)
        put("start", action.start)
        put("end", action.end)
        put("duration", action.duration)
        put("rating", action.rating)
        put("labels", action.labels)
        put("refs", action.refs)
        put("remark", action.remark)
        put("create_time", action.createTime)
        put("update_time", action.updateTime)
    }

    private fun habitValues(habit: HabitDefinition, actionId: String) = ContentValues().apply {
        put("habit_id", habit.id ?: actionId)
        put("action_id", habit.actionId ?: actionId)
        put("category", habit.category)
        put("note", habit.note)
        put("unit", habit.unit)
        put("freq_num", habit.freqNum)
        put("freq_den", habit.freqDen)
        put("question", habit.question)
        put("target_value", habit.targetValue)
        put("target_type", habit.targetType)
        put("create_time", habit.createTime)
        put("update_time", habit.updateTime)
    }

    private fun commandValues(command: CommandRecord) = ContentValues().apply {
        put("command_id", command.id)
        put("cmd", command.cmd)
        put("alias", command.alias)
        put("remark", command.remark)
        put("frequency", command.frequency)
        put("create_time", command.createTime)
        put("update_time", command.updateTime)
    }

    private fun photoAlbumValues(album: PhotoAlbum) = ContentValues().apply {
        put("album_id", album.id)
        put("name", album.name)
        put("type", album.type)
        put("source_roots", album.sourceRoots)
        put("recursive", if (album.recursive) 1 else 0)
        put("cover_photo_id", album.coverPhotoId)
        put("status", album.status)
        put("create_time", album.createTime)
        put("update_time", album.updateTime)
    }

    private fun photoValues(photo: PhotoRecord) = ContentValues().apply {
        put("photo_id", photo.id)
        put("album_id", photo.albumId)
        put("file_name", photo.fileName)
        put("relative_path", photo.relativePath)
        put("source_path", photo.sourcePath)
        put("mime_type", photo.mimeType)
        put("sha256", photo.sha256)
        put("size", photo.size)
        put("width", photo.width)
        put("height", photo.height)
        put("taken_at", photo.takenAt)
        put("metadata_status", photo.metadataStatus)
        put("metadata_json", photo.metadataJson)
        put("status", photo.status)
        put("trashed_at", photo.trashedAt)
        put("create_time", photo.createTime)
        put("update_time", photo.updateTime)
    }

    private fun recommendationValues(recommendation: RecommendRecord) = ContentValues().apply {
        put("recommendation_id", recommendation.id)
        put("data_id", recommendation.dataId)
        put("table_name", recommendation.table)
        put("create_time", recommendation.createTime)
        put("update_time", recommendation.updateTime)
    }

    private fun <T> readRows(
        db: SQLiteDatabase,
        sql: String,
        args: Array<String> = emptyArray(),
        mapper: (Cursor) -> T
    ): List<T> =
        db.rawQuery(sql, args).use { cursor ->
            buildList {
                while (cursor.moveToNext()) add(mapper(cursor))
            }
        }

    private fun <T> readOne(
        db: SQLiteDatabase,
        sql: String,
        args: Array<String>,
        mapper: (Cursor) -> T
    ): T? =
        db.rawQuery(sql, args).use { cursor ->
            if (cursor.moveToFirst()) mapper(cursor) else null
        }

    private fun Cursor.actionRecord() = ActionRecord(
        id = firstString("id", "action_id"),
        name = string("name"),
        icon = nullableString("icon"),
        index = nullableString("action_index"),
        device = nullableString("device"),
        type = string("type"),
        state = string("state"),
        category = nullableString("category"),
        rating = nullableInt("rating"),
        comments = emptyList(),
        labels = nullableString("labels"),
        refs = nullableString("refs"),
        remark = nullableString("remark"),
        start = nullableString("start"),
        end = nullableString("end"),
        duration = nullableInt("duration"),
        createTime = nullableString("create_time"),
        updateTime = nullableString("update_time")
    )

    private fun Cursor.actionComment() = ActionComment(
        id = string("id"),
        actionId = string("action_id"),
        content = string("content"),
        createTime = nullableString("create_time"),
        updateTime = nullableString("update_time")
    )

    private fun Cursor.actionCheckList() = ActionCheckList(
        id = string("id"),
        actionId = string("action_id"),
        content = string("content"),
        first = int("first_value"),
        last = int("last_value"),
        current = int("current_value"),
        createTime = nullableString("create_time"),
        updateTime = nullableString("update_time")
    )

    private fun Cursor.habit() = HabitDefinition(
        id = nullableString("habit_id"),
        actionId = nullableString("action_id"),
        category = string("category"),
        note = nullableString("note"),
        unit = nullableString("unit"),
        freqNum = nullableInt("freq_num"),
        freqDen = nullableInt("freq_den"),
        question = nullableString("question"),
        targetValue = nullableInt("target_value"),
        targetType = nullableString("target_type"),
        createTime = nullableString("create_time"),
        updateTime = nullableString("update_time")
    )

    private fun Cursor.command(tags: List<String>) = CommandRecord(
        id = firstString("id", "command_id"),
        cmd = string("cmd"),
        alias = nullableString("alias"),
        tags = tags,
        remark = nullableString("remark"),
        frequency = nullableInt("frequency"),
        createTime = nullableString("create_time"),
        updateTime = nullableString("update_time")
    )

    private fun Cursor.photoAlbum() = PhotoAlbum(
        id = firstString("id", "album_id"),
        name = string("name"),
        type = string("type"),
        sourceRoots = string("source_roots"),
        recursive = int("recursive") != 0,
        coverPhotoId = nullableString("cover_photo_id"),
        status = string("status"),
        createTime = nullableString("create_time"),
        updateTime = nullableString("update_time")
    )

    private fun Cursor.photo() = PhotoRecord(
        id = firstString("id", "photo_id"),
        albumId = string("album_id"),
        fileName = string("file_name"),
        relativePath = string("relative_path"),
        sourcePath = string("source_path"),
        mimeType = nullableString("mime_type"),
        sha256 = string("sha256"),
        size = long("size"),
        width = nullableInt("width"),
        height = nullableInt("height"),
        takenAt = nullableString("taken_at"),
        metadataStatus = string("metadata_status"),
        metadataJson = nullableString("metadata_json"),
        status = string("status"),
        trashedAt = nullableString("trashed_at"),
        createTime = nullableString("create_time"),
        updateTime = nullableString("update_time")
    )

    private fun Cursor.recommendation() = RecommendRecord(
        id = firstString("id", "recommendation_id"),
        dataId = string("data_id"),
        table = string("table_name"),
        createTime = nullableString("create_time"),
        updateTime = nullableString("update_time")
    )

    private fun Cursor.note() = NoteRecord(
        id = string("id"),
        content = string("content"),
        date = nullableString("date"),
        state = string("state"),
        updateTime = nullableString("update_time")
    )

    private fun Cursor.string(column: String): String =
        getString(getColumnIndexOrThrow(column)).orEmpty()

    private fun Cursor.firstString(vararg columns: String): String =
        columns.firstNotNullOfOrNull { column ->
            val index = getColumnIndex(column)
            if (index >= 0 && !isNull(index)) getString(index) else null
        }.orEmpty()

    private fun Cursor.nullableString(column: String): String? {
        val index = getColumnIndexOrThrow(column)
        return if (isNull(index)) null else getString(index)
    }

    private fun Cursor.int(column: String): Int = getInt(getColumnIndexOrThrow(column))

    private fun Cursor.nullableInt(column: String): Int? {
        val index = getColumnIndexOrThrow(column)
        return if (isNull(index)) null else getInt(index)
    }

    private fun Cursor.long(column: String): Long = getLong(getColumnIndexOrThrow(column))

    private fun upsert(db: SQLiteDatabase, table: String, values: ContentValues) {
        val result = db.insertWithOnConflict(table, null, values, SQLiteDatabase.CONFLICT_REPLACE)
        check(result != -1L) { "更新本地数据失败：${values.get("id") ?: values.get("action_id") ?: table}" }
    }

    private fun insertOrThrow(table: String, values: ContentValues): Long =
        insertOrThrow(writableDatabase, table, values)

    private fun insertOrThrow(db: SQLiteDatabase, table: String, values: ContentValues): Long =
        db.insertOrThrow(table, null, values)

    private fun delete(table: String, where: String?, args: Array<String>?) =
        writableDatabase.delete(table, where, args)

    private fun delete(db: SQLiteDatabase, table: String, where: String?, args: Array<String>?) =
        db.delete(table, where, args)

    private fun deleteAction(db: SQLiteDatabase, actionId: String) {
        delete(db, TABLE_ACTIONS, "id = ?", arrayOf(actionId))
        delete(db, TABLE_COMMENTS, "action_id = ?", arrayOf(actionId))
        delete(db, TABLE_CHECKLISTS, "action_id = ?", arrayOf(actionId))
        delete(db, TABLE_HABITS, "action_id = ?", arrayOf(actionId))
    }

    private fun localRecommendation(actionId: String) = RecommendRecord(
        id = "offline:$actionId",
        dataId = actionId,
        table = "action_record"
    )

    private fun currentDateTime(): String =
        java.time.LocalDateTime.now()
            .format(java.time.format.DateTimeFormatter.ofPattern("yyyy-MM-dd HH:mm:ss"))

    private fun validateIds(ids: List<String>, dataset: String) {
        val invalidId = ids.groupingBy { it }.eachCount()
            .entries.firstOrNull { it.key.isBlank() || it.value > 1 }
        if (invalidId != null) {
            throw IOException("exportAll 返回了无效或重复的${dataset} ID：${invalidId.key}")
        }
    }

    private fun parseQuery(query: String): Map<String, String> =
        query.removePrefix("?")
            .split("&")
            .filter(String::isNotBlank)
            .mapNotNull { pair ->
                val separator = pair.indexOf('=')
                if (separator < 0) return@mapNotNull null
                val key = pair.substring(0, separator)
                val value = pair.substring(separator + 1)
                key.lowercase() to URLDecoder.decode(value, "UTF-8")
            }
            .toMap()

    private fun likeContains(value: String): String =
        "%${value.replace("\\", "\\\\").replace("%", "\\%").replace("_", "\\_")}%"

    private fun String.md5(): String =
        MessageDigest.getInstance("MD5")
            .digest(toByteArray(StandardCharsets.UTF_8))
            .joinToString("") { "%02x".format(it) }

    private fun createTables(db: SQLiteDatabase) {
        db.execSQL(
            """
            CREATE TABLE $TABLE_ACTIONS (
                id TEXT PRIMARY KEY NOT NULL,
                name TEXT NOT NULL,
                icon TEXT,
                action_index TEXT,
                device TEXT,
                type TEXT NOT NULL,
                category TEXT,
                state TEXT NOT NULL,
                start DATETIME,
                end DATETIME,
                duration INTEGER,
                rating INTEGER,
                labels TEXT,
                refs TEXT,
                remark TEXT,
                create_time DATETIME,
                update_time DATETIME
            )
            """.trimIndent()
        )
        db.execSQL(
            """
            CREATE TABLE $TABLE_COMMENTS (
                id TEXT PRIMARY KEY NOT NULL,
                action_id TEXT NOT NULL,
                content TEXT NOT NULL,
                create_time DATETIME,
                update_time DATETIME
            )
            """.trimIndent()
        )
        db.execSQL(
            """
            CREATE TABLE $TABLE_CHECKLISTS (
                id TEXT PRIMARY KEY NOT NULL,
                action_id TEXT NOT NULL,
                content TEXT NOT NULL,
                first_value INTEGER NOT NULL,
                last_value INTEGER NOT NULL,
                current_value INTEGER NOT NULL,
                create_time DATETIME,
                update_time DATETIME
            )
            """.trimIndent()
        )
        db.execSQL(
            """
            CREATE TABLE $TABLE_HABITS (
                habit_id TEXT PRIMARY KEY NOT NULL,
                action_id TEXT NOT NULL UNIQUE,
                category TEXT NOT NULL,
                note TEXT,
                unit TEXT,
                freq_num INTEGER,
                freq_den INTEGER,
                question TEXT,
                target_value INTEGER,
                target_type TEXT,
                create_time DATETIME,
                update_time DATETIME
            )
            """.trimIndent()
        )
        db.execSQL(
            """
            CREATE TABLE $TABLE_NOTES (
                id TEXT PRIMARY KEY NOT NULL,
                content TEXT NOT NULL,
                date DATETIME,
                state TEXT NOT NULL,
                update_time DATETIME
            )
            """.trimIndent()
        )
        db.execSQL(
            """
            CREATE TABLE $TABLE_COMMANDS (
                id TEXT PRIMARY KEY NOT NULL,
                cmd TEXT NOT NULL,
                alias TEXT,
                remark TEXT,
                frequency INTEGER,
                create_time DATETIME,
                update_time DATETIME
            )
            """.trimIndent()
        )
        db.execSQL(
            """
            CREATE TABLE $TABLE_COMMAND_TAGS (
                command_id TEXT NOT NULL,
                position INTEGER NOT NULL,
                tag TEXT NOT NULL,
                PRIMARY KEY (command_id, position)
            )
            """.trimIndent()
        )
        db.execSQL(
            """
            CREATE TABLE $TABLE_RECOMMENDATIONS (
                id TEXT PRIMARY KEY NOT NULL,
                data_id TEXT NOT NULL,
                table_name TEXT NOT NULL,
                create_time DATETIME,
                update_time DATETIME
            )
            """.trimIndent()
        )
        createPhotoTables(db)
        db.execSQL(
            """
            CREATE TABLE $TABLE_ACTION_TYPES (
                id TEXT PRIMARY KEY NOT NULL,
                name TEXT NOT NULL,
                type TEXT NOT NULL,
                create_time DATETIME
            )
            """.trimIndent()
        )
        db.execSQL(
            """
            CREATE TABLE $TABLE_SYNC (
                dataset TEXT PRIMARY KEY NOT NULL,
                synced_at DATETIME NOT NULL
            )
            """.trimIndent()
        )
        createPendingTables(db)
        db.execSQL("CREATE INDEX idx_action_type_created ON $TABLE_ACTIONS(type, create_time DESC)")
        db.execSQL("CREATE INDEX idx_action_state ON $TABLE_ACTIONS(state)")
        db.execSQL("CREATE INDEX idx_action_category ON $TABLE_ACTIONS(category)")
        db.execSQL("CREATE INDEX idx_action_start ON $TABLE_ACTIONS(start)")
        db.execSQL("CREATE INDEX idx_comment_action ON $TABLE_COMMENTS(action_id)")
        db.execSQL("CREATE INDEX idx_checklist_action ON $TABLE_CHECKLISTS(action_id)")
        db.execSQL("CREATE INDEX idx_note_date ON $TABLE_NOTES(date DESC)")
        db.execSQL("CREATE INDEX idx_command_frequency ON $TABLE_COMMANDS(frequency DESC)")
        db.execSQL("CREATE INDEX idx_recommendation_data ON $TABLE_RECOMMENDATIONS(data_id)")
        db.execSQL("CREATE INDEX idx_photo_album_status ON $TABLE_PHOTO_ALBUMS(status)")
        db.execSQL("CREATE INDEX idx_photo_album ON $TABLE_PHOTOS(album_id)")
        db.execSQL("CREATE INDEX idx_photo_status ON $TABLE_PHOTOS(status)")
        db.execSQL("CREATE INDEX idx_pending_order ON $TABLE_PENDING(id)")
    }

    private fun createPhotoTables(db: SQLiteDatabase) {
        db.execSQL(
            """
            CREATE TABLE $TABLE_PHOTO_ALBUMS (
                id TEXT PRIMARY KEY NOT NULL,
                name TEXT NOT NULL,
                type TEXT NOT NULL,
                source_roots TEXT NOT NULL,
                recursive INTEGER NOT NULL,
                cover_photo_id TEXT,
                status TEXT NOT NULL,
                create_time DATETIME,
                update_time DATETIME
            )
            """.trimIndent()
        )
        db.execSQL(
            """
            CREATE TABLE $TABLE_PHOTOS (
                id TEXT PRIMARY KEY NOT NULL,
                album_id TEXT NOT NULL,
                file_name TEXT NOT NULL,
                relative_path TEXT NOT NULL,
                source_path TEXT NOT NULL,
                mime_type TEXT,
                sha256 TEXT NOT NULL,
                size INTEGER NOT NULL,
                width INTEGER,
                height INTEGER,
                taken_at DATETIME,
                metadata_status TEXT NOT NULL,
                metadata_json TEXT,
                status TEXT NOT NULL,
                trashed_at DATETIME,
                create_time DATETIME,
                update_time DATETIME
            )
            """.trimIndent()
        )
        db.execSQL(
            """
            CREATE TABLE $TABLE_SMART_ALBUMS (
                id TEXT PRIMARY KEY NOT NULL,
                name TEXT NOT NULL,
                match_type TEXT NOT NULL,
                rules_json TEXT NOT NULL,
                enabled INTEGER NOT NULL,
                create_time DATETIME,
                update_time DATETIME
            )
            """.trimIndent()
        )
    }

    private fun createPendingTables(db: SQLiteDatabase) {
        db.execSQL(
            """
            CREATE TABLE $TABLE_PENDING (
                id INTEGER PRIMARY KEY AUTOINCREMENT,
                entity TEXT NOT NULL,
                entity_id TEXT NOT NULL,
                operation TEXT NOT NULL,
                target_id TEXT
            )
            """.trimIndent()
        )
        db.execSQL(
            """
            CREATE TABLE $TABLE_PENDING_ACTIONS (
                pending_id INTEGER PRIMARY KEY NOT NULL,
                action_id TEXT NOT NULL,
                name TEXT NOT NULL,
                icon TEXT,
                action_index TEXT,
                device TEXT,
                type TEXT NOT NULL,
                category TEXT,
                state TEXT NOT NULL,
                start DATETIME,
                end DATETIME,
                duration INTEGER,
                rating INTEGER,
                labels TEXT,
                refs TEXT,
                remark TEXT,
                create_time DATETIME,
                update_time DATETIME
            )
            """.trimIndent()
        )
        db.execSQL(
            """
            CREATE TABLE $TABLE_PENDING_HABITS (
                pending_id INTEGER PRIMARY KEY NOT NULL,
                habit_id TEXT NOT NULL,
                action_id TEXT NOT NULL,
                category TEXT NOT NULL,
                note TEXT,
                unit TEXT,
                freq_num INTEGER,
                freq_den INTEGER,
                question TEXT,
                target_value INTEGER,
                target_type TEXT,
                create_time DATETIME,
                update_time DATETIME
            )
            """.trimIndent()
        )
        db.execSQL(
            """
            CREATE TABLE $TABLE_PENDING_COMMENTS (
                pending_id INTEGER NOT NULL,
                id TEXT NOT NULL,
                action_id TEXT NOT NULL,
                content TEXT NOT NULL,
                create_time DATETIME,
                update_time DATETIME,
                PRIMARY KEY (pending_id, id)
            )
            """.trimIndent()
        )
        db.execSQL(
            """
            CREATE TABLE $TABLE_PENDING_CHECKLISTS (
                pending_id INTEGER NOT NULL,
                id TEXT NOT NULL,
                action_id TEXT NOT NULL,
                content TEXT NOT NULL,
                first_value INTEGER NOT NULL,
                last_value INTEGER NOT NULL,
                current_value INTEGER NOT NULL,
                create_time DATETIME,
                update_time DATETIME,
                PRIMARY KEY (pending_id, id)
            )
            """.trimIndent()
        )
        db.execSQL(
            """
            CREATE TABLE $TABLE_PENDING_COMMANDS (
                pending_id INTEGER PRIMARY KEY NOT NULL,
                command_id TEXT NOT NULL,
                cmd TEXT NOT NULL,
                alias TEXT,
                remark TEXT,
                frequency INTEGER,
                create_time DATETIME,
                update_time DATETIME
            )
            """.trimIndent()
        )
        db.execSQL(
            """
            CREATE TABLE $TABLE_PENDING_COMMAND_TAGS (
                pending_id INTEGER NOT NULL,
                position INTEGER NOT NULL,
                tag TEXT NOT NULL,
                PRIMARY KEY (pending_id, position)
            )
            """.trimIndent()
        )
        db.execSQL(
            """
            CREATE TABLE $TABLE_PENDING_PHOTO_ALBUMS (
                pending_id INTEGER PRIMARY KEY NOT NULL,
                album_id TEXT NOT NULL,
                name TEXT NOT NULL,
                type TEXT NOT NULL,
                source_roots TEXT NOT NULL,
                recursive INTEGER NOT NULL,
                cover_photo_id TEXT,
                status TEXT NOT NULL,
                create_time DATETIME,
                update_time DATETIME
            )
            """.trimIndent()
        )
        db.execSQL(
            """
            CREATE TABLE $TABLE_PENDING_PHOTOS (
                pending_id INTEGER PRIMARY KEY NOT NULL,
                photo_id TEXT NOT NULL,
                album_id TEXT NOT NULL,
                file_name TEXT NOT NULL,
                relative_path TEXT NOT NULL,
                source_path TEXT NOT NULL,
                mime_type TEXT,
                sha256 TEXT NOT NULL,
                size INTEGER NOT NULL,
                width INTEGER,
                height INTEGER,
                taken_at DATETIME,
                metadata_status TEXT NOT NULL,
                metadata_json TEXT,
                status TEXT NOT NULL,
                trashed_at DATETIME,
                create_time DATETIME,
                update_time DATETIME
            )
            """.trimIndent()
        )
        db.execSQL(
            """
            CREATE TABLE $TABLE_PENDING_RECOMMENDATIONS (
                pending_id INTEGER PRIMARY KEY NOT NULL,
                recommendation_id TEXT NOT NULL,
                data_id TEXT NOT NULL,
                table_name TEXT NOT NULL,
                create_time DATETIME,
                update_time DATETIME
            )
            """.trimIndent()
        )
    }

    private fun dropTables(db: SQLiteDatabase) {
        ALL_TABLES.forEach { db.execSQL("DROP TABLE IF EXISTS $it") }
    }

    companion object {
        private const val DATABASE_NAME = "sourcebox-local.db"
        private const val DATABASE_VERSION = 2
        private const val TABLE_ACTIONS = "action_records"
        private const val TABLE_COMMENTS = "action_comments"
        private const val TABLE_CHECKLISTS = "action_checklists"
        private const val TABLE_HABITS = "habits"
        private const val TABLE_NOTES = "notes"
        private const val TABLE_COMMANDS = "commands"
        private const val TABLE_COMMAND_TAGS = "command_tags"
        private const val TABLE_RECOMMENDATIONS = "recommendations"
        private const val TABLE_PHOTO_ALBUMS = "photo_albums"
        private const val TABLE_PHOTOS = "photos"
        private const val TABLE_SMART_ALBUMS = "smart_albums"
        private const val TABLE_ACTION_TYPES = "action_types"
        private const val TABLE_SYNC = "sync_metadata"
        private const val TABLE_PENDING = "pending_changes"
        private const val TABLE_PENDING_ACTIONS = "pending_action_records"
        private const val TABLE_PENDING_HABITS = "pending_habits"
        private const val TABLE_PENDING_COMMENTS = "pending_action_comments"
        private const val TABLE_PENDING_CHECKLISTS = "pending_action_checklists"
        private const val TABLE_PENDING_COMMANDS = "pending_commands"
        private const val TABLE_PENDING_COMMAND_TAGS = "pending_command_tags"
        private const val TABLE_PENDING_PHOTO_ALBUMS = "pending_photo_albums"
        private const val TABLE_PENDING_PHOTOS = "pending_photos"
        private const val TABLE_PENDING_RECOMMENDATIONS = "pending_recommendations"

        private const val ENTITY_ACTION = "action"
        private const val ENTITY_COMMAND = "command"
        private const val ENTITY_PHOTO_ALBUM = "photo_album"
        private const val ENTITY_PHOTO = "photo"
        private const val ENTITY_RECOMMENDATION = "recommendation"

        private const val OP_SAVE = "save"
        private const val OP_DELETE = "delete"
        private const val OP_HABIT_SAVE = "habit_save"
        private const val OP_HABIT_VALUE = "habit_value"
        private const val OP_HABIT_DELETE = "habit_delete"
        private const val OP_COMMENT = "comment"
        private const val OP_CHECKLIST_SAVE = "checklist_save"
        private const val OP_CHECKLIST_DELETE = "checklist_delete"
        private const val OP_ALBUM_SAVE = "album_save"
        private const val OP_ALBUM_DELETE = "album_delete"
        private const val OP_PHOTO_TRASH = "photo_trash"
        private const val OP_PHOTO_RESTORE = "photo_restore"

        private const val STATUS_NORMAL = "NORMAL"
        private const val STATUS_DELETED = "DELETED"
        private const val STATUS_TRASH = "TRASH"

        private val SYNCED_DATASETS = setOf(
            "actions", "commands", "photos", "photo_albums",
            "smart_albums", "recommendations", "types"
        )

        private val ALL_TABLES = listOf(
            TABLE_ACTIONS,
            TABLE_COMMENTS,
            TABLE_CHECKLISTS,
            TABLE_HABITS,
            TABLE_NOTES,
            TABLE_COMMANDS,
            TABLE_COMMAND_TAGS,
            TABLE_RECOMMENDATIONS,
            TABLE_PHOTO_ALBUMS,
            TABLE_PHOTOS,
            TABLE_SMART_ALBUMS,
            TABLE_ACTION_TYPES,
            TABLE_SYNC,
            TABLE_PENDING,
            TABLE_PENDING_ACTIONS,
            TABLE_PENDING_HABITS,
            TABLE_PENDING_COMMENTS,
            TABLE_PENDING_CHECKLISTS,
            TABLE_PENDING_COMMANDS,
            TABLE_PENDING_COMMAND_TAGS,
            TABLE_PENDING_PHOTO_ALBUMS,
            TABLE_PENDING_PHOTOS,
            TABLE_PENDING_RECOMMENDATIONS
        )
    }
}
