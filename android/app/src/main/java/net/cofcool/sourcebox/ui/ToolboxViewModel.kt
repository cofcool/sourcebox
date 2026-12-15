package net.cofcool.sourcebox.ui

import android.Manifest
import android.app.Application
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.content.Context
import android.content.pm.PackageManager
import android.media.AudioAttributes
import android.media.RingtoneManager
import android.net.ConnectivityManager
import android.net.Network
import android.net.Uri
import android.os.Build
import android.os.SystemClock
import android.util.Log
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.async
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import net.cofcool.sourcebox.data.ActionCheckList
import net.cofcool.sourcebox.data.ActionComment
import net.cofcool.sourcebox.data.ActionExport
import net.cofcool.sourcebox.data.ActionExportDatabase
import net.cofcool.sourcebox.data.ActionRecord
import net.cofcool.sourcebox.data.ActionStatistics
import net.cofcool.sourcebox.data.ActionTypeResponse
import net.cofcool.sourcebox.data.CommandRecord
import net.cofcool.sourcebox.data.HabitDefinition
import net.cofcool.sourcebox.data.HabitRecord
import net.cofcool.sourcebox.data.IncrementalSyncEngine
import net.cofcool.sourcebox.data.NoteRecord
import net.cofcool.sourcebox.data.PhotoAlbum
import net.cofcool.sourcebox.data.PhotoBackupConfig
import net.cofcool.sourcebox.data.PhotoBackupJob
import net.cofcool.sourcebox.data.PhotoExport
import net.cofcool.sourcebox.data.SmartAlbum
import net.cofcool.sourcebox.data.PhotoRecord
import net.cofcool.sourcebox.data.RecommendRecord
import net.cofcool.sourcebox.data.ServerResponseException
import net.cofcool.sourcebox.data.SourceboxApi
import net.cofcool.sourcebox.data.TimerDailyStatistic
import net.cofcool.sourcebox.data.TimerRuleSettings
import net.cofcool.sourcebox.data.TodoRecord
import net.cofcool.sourcebox.data.ToolInfo
import net.cofcool.sourcebox.data.isHabitRequiredOnDate
import net.cofcool.sourcebox.data.isTimerRule
import net.cofcool.sourcebox.data.parseTimerRule
import net.cofcool.sourcebox.data.timerRuleRemark
import java.io.IOException
import java.nio.charset.StandardCharsets
import java.security.MessageDigest
import java.time.LocalDate
import java.util.UUID
import kotlin.time.Duration.Companion.milliseconds

private const val DIRTY_SYNC_RETRY_INTERVAL = 30_000L
private const val TIMER_NOTIFICATION_CHANNEL = "pomodoro_timer_alarm"
private const val TIMER_NOTIFICATION_ID = 1001

data class PomodoroTimerState(
    val workMinutes: Int = 40,
    val breakMinutes: Int = 5,
    val isWorkPhase: Boolean = true,
    val remainingSeconds: Long = 40 * 60L,
    val isRunning: Boolean = false,
    val isPaused: Boolean = false,
    val completedCycles: Int = 0
)

data class LanShareUploadState(
    val totalFiles: Int = 0,
    val currentFileIndex: Int = 0,
    val currentFileName: String = "",
    val bytesSent: Long = 0,
    val totalBytes: Long = -1,
    val completedFiles: List<String> = emptyList(),
    val isComplete: Boolean = false,
    val error: String? = null
)

data class LanShareDownloadState(
    val files: List<String> = emptyList(),
    val selectedFiles: Set<String> = emptySet(),
    val isListing: Boolean = false,
    val totalFiles: Int = 0,
    val currentFileIndex: Int = 0,
    val currentFileName: String = "",
    val bytesReceived: Long = 0,
    val totalBytes: Long = -1,
    val completedFiles: List<String> = emptyList(),
    val isComplete: Boolean = false,
    val error: String? = null
)

private data class ExportData(
    val actions: List<ActionExport>,
    val commands: List<CommandRecord>,
    val types: ActionTypeResponse,
    val photos: PhotoExport,
    val recommendations: List<RecommendRecord>
)

class ToolboxViewModel(application: Application) : AndroidViewModel(application) {
    private val api = SourceboxApi(application)
    private val actionDatabase = ActionExportDatabase(application)
    private val notificationManager =
        application.getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
    private val syncMutex = Mutex()
    private val syncEngine = IncrementalSyncEngine()
    private var timerJob: Job? = null
    private var timerDeadlineElapsed = 0L
    private var activeTimerRuleId: String? = null
    var timerState by mutableStateOf(PomodoroTimerState())
        private set
    var timerRules by mutableStateOf<List<ActionRecord>>(emptyList())
        private set
    var timerDailyStats by mutableStateOf<List<TimerDailyStatistic>>(emptyList())
        private set
    var lanShareUploadState by mutableStateOf(LanShareUploadState())
        private set
    var lanShareDownloadState by mutableStateOf(LanShareDownloadState())
        private set
    private val connectivityManager =
        application.getSystemService(Context.CONNECTIVITY_SERVICE) as ConnectivityManager
    private val networkCallback = object : ConnectivityManager.NetworkCallback() {
        override fun onAvailable(network: Network) {
            viewModelScope.launch { retryPendingChanges() }
        }
    }

    var tools by mutableStateOf<List<ToolInfo>>(emptyList())
        private set
    var notes by mutableStateOf<List<NoteRecord>>(emptyList())
        private set
    var todos by mutableStateOf<List<TodoRecord>>(emptyList())
        private set
    var todoHasNextPage by mutableStateOf(false)
        private set
    var todayActions by mutableStateOf<List<ActionRecord>>(emptyList())
        private set
    var recommendedIds by mutableStateOf(
        actionDatabase.recommendations().map { it.dataId }.toSet()
    )
        private set
    var commands by mutableStateOf<List<CommandRecord>>(emptyList())
        private set
    var records by mutableStateOf<List<ActionRecord>>(emptyList())
        private set
    var habits by mutableStateOf<List<ActionRecord>>(emptyList())
        private set
    var habitExports by mutableStateOf<Map<String, ActionExport>>(emptyMap())
        private set
    var books by mutableStateOf<List<ActionRecord>>(emptyList())
        private set
    var bookHasNextPage by mutableStateOf(false)
        private set
    var habitRecordDetails by mutableStateOf<HabitRecord?>(null)
        private set
    var recordCandidates by mutableStateOf<List<ActionRecord>>(emptyList())
        private set
    private var recordCandidateQuery = ""
    var actionReferenceNames by mutableStateOf<Map<String, String>>(emptyMap())
        private set
    var actionReferenceCandidates by mutableStateOf<List<ActionRecord>>(emptyList())
        private set
    private var actionReferenceSearchKey = ""
    private var currentTodoQuery = ""
    private var currentTodoPage = 1
    private var currentTodoState = "todo"
    private var currentHabitQuery = ""
    private var currentHabitState = "doing"
    private var habitRefreshRequestId = 0L
    var recordCategories by mutableStateOf<List<String>>(emptyList())
        private set
    var recordLabels by mutableStateOf<List<String>>(emptyList())
        private set
    var recordComments by mutableStateOf<List<ActionComment>>(emptyList())
        private set
    var recordChecklists by mutableStateOf<List<ActionCheckList>>(emptyList())
        private set
    var recordHasNextPage by mutableStateOf(false)
        private set
    var actionSearchResults by mutableStateOf<List<ActionRecord>>(emptyList())
        private set
    var actionSearchCategories by mutableStateOf<List<String>>(emptyList())
        private set
    var actionSearchStates by mutableStateOf<List<String>>(emptyList())
        private set
    var savedRecord by mutableStateOf<ActionRecord?>(null)
        private set
    var message by mutableStateOf("")
        private set
    var busy by mutableStateOf(false)
        private set
    var baseUrl by mutableStateOf(api.baseUrl())
        private set
    var username by mutableStateOf(api.username())
        private set
    var password by mutableStateOf(api.password())
        private set
    var localActionCount by mutableStateOf(actionDatabase.actionCount())
        private set
    var lastActionSync by mutableStateOf(actionDatabase.lastSyncedAt())
        private set
    var localNoteCount by mutableStateOf(actionDatabase.noteCount())
        private set
    var pendingChangeCount by mutableStateOf(actionDatabase.pendingChangeCount())
        private set
    var lastTypeSync by mutableStateOf(actionDatabase.lastSyncedAt("types"))
        private set

    init {
        createTimerNotificationChannel()
        connectivityManager.registerDefaultNetworkCallback(networkCallback)
        refreshTools()
        syncAllData()
        viewModelScope.launch {
            while (isActive) {
                delay(DIRTY_SYNC_RETRY_INTERVAL.milliseconds)
                retryPendingChanges()
            }
        }
    }

    fun refreshTools() = perform {
        tools = api.tools()
        message = "已连接，加载 ${tools.size} 个工具"
    }

    suspend fun actionStatistics(year: String, state: String, category: String): ActionStatistics =
        withContext(Dispatchers.IO) { actionDatabase.actionStatistics(year, state, category) }

    suspend fun photoAlbums(): List<PhotoAlbum> =
        withContext(Dispatchers.IO) { actionDatabase.photoAlbums() }

    suspend fun savePhotoAlbum(album: PhotoAlbum): PhotoAlbum =
        writeWithOfflineFallback {
            withContext(Dispatchers.IO) { actionDatabase.markPhotoAlbumDirty(album) }
        }.first

    suspend fun deletePhotoAlbum(albumId: String) {
        writeDeleteWithOfflineFallback {
            withContext(Dispatchers.IO) { actionDatabase.markPhotoAlbumDeleted(albumId) }
        }
    }

    suspend fun photoAlbumPhotos(albumId: String): List<PhotoRecord> =
        withContext(Dispatchers.IO) { actionDatabase.photoAlbumPhotos(albumId) }

    suspend fun smartAlbums(): List<SmartAlbum> =
        withContext(Dispatchers.IO) { api.smartAlbums() }

    suspend fun downloadBook(actionId: String, directoryUri: String): Uri =
        api.downloadBook(actionId, directoryUri)

    suspend fun saveSmartAlbum(album: SmartAlbum): SmartAlbum =
        withContext(Dispatchers.IO) { api.saveSmartAlbum(album) }

    suspend fun smartAlbumPhotos(albumId: String): List<PhotoRecord> =
        withContext(Dispatchers.IO) { api.smartAlbumPhotos(albumId) }

    suspend fun updatePhotoTags(photoId: String, tags: List<String>): PhotoRecord =
        withContext(Dispatchers.IO) {
            api.updatePhotoTags(photoId, tags).also { photo ->
                actionDatabase.cachePhotoMetadata(photo.id, photo.metadataJson, photo.updateTime)
            }
        }

    suspend fun scanPhotoAlbum(albumId: String) =
        withContext(Dispatchers.IO) { api.scanPhotoAlbum(albumId) }

    suspend fun trashPhoto(photoId: String) {
        writeWithOfflineFallback {
            withContext(Dispatchers.IO) { actionDatabase.markPhotoTrashed(photoId) }
        }
    }

    suspend fun restorePhoto(photoId: String) {
        writeWithOfflineFallback {
            withContext(Dispatchers.IO) { actionDatabase.markPhotoRestored(photoId) }
        }
    }

    fun photoThumbnailUrl(photoId: String): String = api.photoThumbnailUrl(photoId)

    fun photoContentUrl(photoId: String): String = api.photoContentUrl(photoId)

    suspend fun downloadPhoto(photo: PhotoRecord): Uri =
        api.downloadPhoto(
            getApplication(),
            photo.id,
            photo.fileName,
            photo.mimeType
        )

    fun photoBackupConfigs(): List<PhotoBackupConfig> = api.photoBackupConfigs()

    fun savePhotoBackupConfigs(configs: List<PhotoBackupConfig>) {
        api.savePhotoBackupConfigs(configs)
    }

    suspend fun createPhotoBackup(albumId: String, sourceDirectory: String): PhotoBackupJob =
        withContext(Dispatchers.IO) { api.createPhotoBackup(albumId, sourceDirectory) }

    suspend fun uploadPhotoBackupItem(
        jobId: String,
        albumId: String,
        sourceUri: Uri,
        relativePath: String
    ): PhotoBackupJob =
        withContext(Dispatchers.IO) {
            api.uploadPhotoBackupItem(jobId, albumId, sourceUri, relativePath)
        }

    suspend fun finishPhotoBackup(jobId: String): PhotoBackupJob =
        withContext(Dispatchers.IO) { api.finishPhotoBackup(jobId) }

    suspend fun photoBackupJob(jobId: String): PhotoBackupJob =
        withContext(Dispatchers.IO) { api.photoBackupJob(jobId) }

    fun photoNeedsIncrementalBackup(
        sourceDirectory: String,
        albumId: String,
        relativePath: String,
        size: Long,
        lastModified: Long
    ): Boolean =
        api.photoNeedsIncrementalBackup(sourceDirectory, albumId, relativePath, size, lastModified)

    fun markPhotoIncrementalBackup(
        sourceDirectory: String,
        albumId: String,
        relativePath: String,
        size: Long,
        lastModified: Long
    ) {
        api.markPhotoIncrementalBackup(sourceDirectory, albumId, relativePath, size, lastModified)
    }

    fun refreshTodayActions() = perform {
        loadTodayActions()
    }

    fun refreshRecommendations() = perform {
        loadTodayActions()
    }

    fun setRecommended(actionId: String, recommended: Boolean) = perform {
        require(actionId.isNotBlank()) { "行动 ID 不能为空" }
        val (_, offline) = writeWithOfflineFallback(
            offline = {
                withContext(Dispatchers.IO) {
                    actionDatabase.markRecommendationDirty(actionId, recommended)
                }
            }
        )
        recommendedIds = withContext(Dispatchers.IO) {
            actionDatabase.recommendations().map { it.dataId }.toSet()
        }
        refreshPendingCount()
        message = when {
            offline && recommended -> "已保存推荐，联网后同步"
            offline -> "已保存取消推荐，联网后同步"
            recommended -> "已推荐到首页"
            else -> "已取消推荐"
        }
    }

    private suspend fun loadTodayActions() {
        val today = java.time.LocalDate.now()
        val recommendations = withContext(Dispatchers.IO) {
            actionDatabase.recommendations()
                .filter { it.table == "action_record" }
        }
        recommendedIds = recommendations.map { it.dataId }.toSet()
        todayActions = withContext(Dispatchers.IO) {
            val date = today.toString()
            val todayTodos = actionDatabase.actionsStartingOn(date, "todo")
            val activeRecords = actionDatabase.randomActions("record", "doing", 5)
            val dueHabits = actionDatabase.allHabitExports()
                .filter { export ->
                    export.record.state == "doing"
                }
                .filter { export ->
                    val habit = export.habit
                    val ck = export.checklists
                    val completedDate = ck
                        .asSequence()
                        .filter { it.current >= 1 }
                        .mapNotNull { entry ->
                            entry.createTime?.take(10)?.let {
                                runCatching {
                                    LocalDate.parse(it)
                                }.getOrNull()
                            }
                        }
                        .maxOrNull()
                    val d = completedDate ?: LocalDate.parse(habit?.createTime!!.take(10))

                    isHabitRequiredOnDate(
                        d,
                        habit?.freqNum,
                        habit?.freqDen,
                        today
                    )
                }
                .map { it.record }
            val recommendedActions = recommendations.mapNotNull { recommendation ->
                actionDatabase.actionDetails(recommendation.dataId)?.record
            }
            (todayTodos + activeRecords + dueHabits + recommendedActions)
                .distinctBy { it.id }
                .sortedByDescending { it.start.orEmpty() }
        }
    }

    fun clearLocalDatabase() = perform {
        syncMutex.withLock {
            withContext(Dispatchers.IO) { actionDatabase.clearLocalData() }
        }
        notes = emptyList()
        todos = emptyList()
        todayActions = emptyList()
        commands = emptyList()
        records = emptyList()
        habits = emptyList()
        habitExports = emptyMap()
        books = emptyList()
        bookHasNextPage = false
        habitRecordDetails = null
        recordCandidates = emptyList()
        recordCandidateQuery = ""
        actionReferenceNames = emptyMap()
        actionReferenceCandidates = emptyList()
        actionReferenceSearchKey = ""
        recordCategories = emptyList()
        recordLabels = emptyList()
        recordComments = emptyList()
        recordChecklists = emptyList()
        recordHasNextPage = false
        actionSearchResults = emptyList()
        actionSearchCategories = emptyList()
        actionSearchStates = emptyList()
        savedRecord = null
        timerRules = emptyList()
        timerDailyStats = emptyList()
        timerJob?.cancel()
        timerJob = null
        activeTimerRuleId = null
        timerState = PomodoroTimerState()
        localActionCount = 0
        localNoteCount = 0
        lastActionSync = null
        lastTypeSync = null
        pendingChangeCount = 0
        message = "本地数据库和离线待同步修改已清除"
    }

    fun showMessage(text: String) {
        message = text
    }

    fun uploadTextFile(content: String) = perform {
        api.uploadTextFile("text-editor.txt", content)
        message = "文本已上传"
    }

    fun uploadLanShareFiles(receiverUrl: String, token: String, files: List<Uri>) = perform {
        require(files.isNotEmpty()) { "请先选择要上传的文件" }
        lanShareUploadState = LanShareUploadState(totalFiles = files.size)
        files.forEachIndexed { index, uri ->
            lanShareUploadState = lanShareUploadState.copy(
                currentFileIndex = index + 1,
                currentFileName = uri.lastPathSegment?.substringAfterLast('/') ?: "文件 ${index + 1}",
                bytesSent = 0,
                totalBytes = -1,
                error = null
            )
            try {
                val result = api.uploadLanShareFile(getApplication(), receiverUrl, token, uri) { name, sent, total ->
                    viewModelScope.launch {
                        lanShareUploadState = lanShareUploadState.copy(
                            currentFileName = name,
                            bytesSent = sent,
                            totalBytes = total
                        )
                    }
                }
                lanShareUploadState = lanShareUploadState.copy(
                    completedFiles = lanShareUploadState.completedFiles + result,
                    bytesSent = lanShareUploadState.totalBytes.coerceAtLeast(lanShareUploadState.bytesSent)
                )
            } catch (error: Exception) {
                lanShareUploadState = lanShareUploadState.copy(error = error.message ?: "未知错误")
                throw IOException(
                    "已上传 ${lanShareUploadState.completedFiles.size}/${files.size} 个文件；第 ${index + 1} 个文件失败：${error.message ?: "未知错误"}",
                    error
                )
            }
        }
        lanShareUploadState = lanShareUploadState.copy(isComplete = true)
        message = "已上传 ${lanShareUploadState.completedFiles.size} 个文件"
    }

    fun listLanShareFiles(receiverUrl: String, token: String, path: String) = perform {
        lanShareDownloadState = LanShareDownloadState(isListing = true)
        try {
            val files = api.listLanShareFiles(receiverUrl, token, path)
            lanShareDownloadState = LanShareDownloadState(files = files)
            message = "找到 ${files.size} 个文件"
        } catch (error: Exception) {
            lanShareDownloadState = lanShareDownloadState.copy(isListing = false, error = error.message ?: "获取文件列表失败")
            throw error
        }
    }

    fun resetLanShareDownloadState() {
        lanShareDownloadState = LanShareDownloadState()
    }

    fun toggleLanShareDownloadFile(path: String, selected: Boolean) {
        val selection = lanShareDownloadState.selectedFiles.toMutableSet()
        if (selected) selection.add(path) else selection.remove(path)
        lanShareDownloadState = lanShareDownloadState.copy(selectedFiles = selection)
    }

    fun downloadLanShareFiles(receiverUrl: String, token: String, files: List<String>) = perform {
        require(files.isNotEmpty()) { "请先选择要下载的文件" }
        lanShareDownloadState = LanShareDownloadState(
            files = lanShareDownloadState.files,
            selectedFiles = files.toSet(),
            totalFiles = files.size
        )
        files.forEachIndexed { index, path ->
            lanShareDownloadState = lanShareDownloadState.copy(
                currentFileIndex = index + 1,
                currentFileName = path,
                bytesReceived = 0,
                totalBytes = -1,
                error = null
            )
            try {
                val destination = api.downloadLanShareFile(getApplication(), receiverUrl, token, path) { name, received, total ->
                    viewModelScope.launch {
                        lanShareDownloadState = lanShareDownloadState.copy(
                            currentFileName = name,
                            bytesReceived = received,
                            totalBytes = total
                        )
                    }
                }
                lanShareDownloadState = lanShareDownloadState.copy(
                    completedFiles = lanShareDownloadState.completedFiles + destination,
                    bytesReceived = lanShareDownloadState.totalBytes.coerceAtLeast(lanShareDownloadState.bytesReceived)
                )
            } catch (error: Exception) {
                lanShareDownloadState = lanShareDownloadState.copy(error = error.message ?: "下载失败")
                throw IOException(
                    "已下载 ${lanShareDownloadState.completedFiles.size}/${files.size} 个文件；第 ${index + 1} 个文件失败：${error.message ?: "未知错误"}",
                    error
                )
            }
        }
        lanShareDownloadState = lanShareDownloadState.copy(isComplete = true)
        message = "已下载 ${lanShareDownloadState.completedFiles.size} 个文件到 Downloads/Sourcebox"
    }

    fun refreshTimerRules() = perform {
        refreshTimerData()
    }

    fun prepareTimerRule(rule: ActionRecord?): Boolean {
        val ruleId = rule?.id?.takeIf(String::isNotBlank)
        if (timerState.isRunning || timerState.isPaused) {
            if (ruleId == activeTimerRuleId) return true
            message = "当前计时尚未结束，请先重置后再切换规则"
            return false
        }
        val settings = parseTimerRule(rule?.remark) ?: TimerRuleSettings(40, 5)
        if (ruleId != activeTimerRuleId) timerDailyStats = emptyList()
        activeTimerRuleId = ruleId
        timerState = PomodoroTimerState(
            workMinutes = settings.workMinutes,
            breakMinutes = settings.breakMinutes,
            remainingSeconds = settings.workMinutes * 60L
        )
        return true
    }

    fun refreshTimerStatistics(ruleId: String) {
        timerDailyStats = emptyList()
        if (ruleId.isBlank()) return
        viewModelScope.launch {
            try {
                val statistics = withContext(Dispatchers.IO) {
                    actionDatabase.timerDailyStatistics(ruleId)
                }
                if (activeTimerRuleId == ruleId) timerDailyStats = statistics
            } catch (error: Exception) {
                if (activeTimerRuleId == ruleId) {
                    message = "计时统计加载失败：${error.message ?: "未知错误"}"
                }
            }
        }
    }

    fun saveTimerRule(
        rule: ActionRecord,
        name: String,
        workMinutes: Int,
        breakMinutes: Int,
        onSaved: (ActionRecord) -> Unit = {}
    ) = perform(
        onSuccess = { (saved, isDirty) ->
            refreshTimerData()
            refreshPendingCount()
            if (!timerState.isRunning && !timerState.isPaused) {
                activeTimerRuleId = saved.id
                timerState = PomodoroTimerState(
                    workMinutes = workMinutes,
                    breakMinutes = breakMinutes,
                    remainingSeconds = workMinutes * 60L
                )
            }
            message = if (isDirty) "计时规则已保存到本地，等待联网同步" else "计时规则已保存"
            onSaved(saved)
        }
    ) {
        require(name.isNotBlank()) { "规则名称不能为空" }
        require(workMinutes in 1..240 && breakMinutes in 1..240) {
            "专注和休息时长必须在 1 到 240 分钟之间"
        }
        val now = currentRecordDateTime()
        val prepared = rule.copy(
            id = rule.id.ifBlank { UUID.randomUUID().toString().replace("-", "") },
            name = name.trim(),
            type = "timer",
            state = rule.state.ifBlank { "doing" },
            remark = timerRuleRemark(TimerRuleSettings(workMinutes, breakMinutes)),
            start = rule.start ?: now,
            createTime = rule.createTime ?: now
        )
        val (saved, isDirty) = writeWithOfflineFallback(
            offline = {
                withContext(Dispatchers.IO) { actionDatabase.markActionDirty(prepared) }
                prepared
            }
        )
        saved to isDirty
    }

    fun startPomodoro(
        rule: ActionRecord,
        workMinutes: Int,
        breakMinutes: Int
    ) {
        if (busy || timerState.isRunning) return
        if (timerState.isPaused) {
            if (rule.id != activeTimerRuleId) {
                message = "当前暂停的计时属于其他规则"
                return
            }
            beginTimerCountdown(timerState.remainingSeconds)
            return
        }
        if (workMinutes !in 1..240 || breakMinutes !in 1..240) {
            message = "专注和休息时长必须在 1 到 240 分钟之间"
            return
        }
        if (rule.id.isBlank()) {
            message = "请先保存计时规则，再开始计时"
            return
        }
        activeTimerRuleId = rule.id
        timerState = PomodoroTimerState(
            workMinutes = workMinutes,
            breakMinutes = breakMinutes,
            remainingSeconds = workMinutes * 60L
        )
        beginTimerCountdown(timerState.remainingSeconds)
    }

    fun pausePomodoro() {
        if (!timerState.isRunning) return
        val remaining = ((timerDeadlineElapsed - SystemClock.elapsedRealtime() + 999) / 1000)
            .coerceIn(0, timerState.remainingSeconds)
        timerJob?.cancel()
        timerJob = null
        timerState = timerState.copy(
            remainingSeconds = remaining,
            isRunning = false,
            isPaused = true
        )
    }

    fun resetPomodoro() {
        val current = timerState
        if (current.isRunning || current.isPaused) {
            val remainingSeconds = if (current.isRunning) {
                ((timerDeadlineElapsed - SystemClock.elapsedRealtime() + 999) / 1000)
                    .coerceIn(0, current.remainingSeconds)
            } else {
                current.remainingSeconds
            }
            val elapsedSeconds = (phaseDurationSeconds(current) - remainingSeconds).coerceAtLeast(0)
            val ruleId = activeTimerRuleId
            if (elapsedSeconds > 0 && !ruleId.isNullOrBlank()) {
                saveTimerPhase(
                    ruleId,
                    current.isWorkPhase,
                    elapsedSeconds,
                    if (current.isWorkPhase) current.workMinutes else current.breakMinutes
                )
            }
        }
        timerJob?.cancel()
        timerJob = null
        timerState = timerState.copy(
            isWorkPhase = true,
            remainingSeconds = timerState.workMinutes * 60L,
            isRunning = false,
            isPaused = false
        )
    }

    private fun beginTimerCountdown(seconds: Long) {
        timerJob?.cancel()
        timerDeadlineElapsed = SystemClock.elapsedRealtime() + seconds * 1000
        timerState = timerState.copy(isRunning = true, isPaused = false)
        timerJob = viewModelScope.launch {
            while (timerState.isRunning) {
                delay(1_000)
                val remaining = ((timerDeadlineElapsed - SystemClock.elapsedRealtime() + 999) / 1000)
                    .coerceAtLeast(0)
                timerState = timerState.copy(remainingSeconds = remaining)
                if (remaining == 0L) {
                    completeTimerPhase()
                    break
                }
            }
        }
    }

    private fun completeTimerPhase() {
        val finished = timerState
        val durationSeconds = phaseDurationSeconds(finished)
        activeTimerRuleId?.let { ruleId ->
            saveTimerPhase(
                ruleId,
                finished.isWorkPhase,
                durationSeconds,
                if (finished.isWorkPhase) finished.workMinutes else finished.breakMinutes
            )
        }
        if (finished.isWorkPhase) {
            notifyTimer("专注时间结束", "休息时间到了，请放松一下。")
            timerState = finished.copy(
                isWorkPhase = false,
                remainingSeconds = finished.breakMinutes * 60L,
                isRunning = false,
                isPaused = false
            )
            beginTimerCountdown(timerState.remainingSeconds)
        } else {
            notifyTimer("休息时间结束", "本轮番茄钟已完成，可以开始下一轮专注。")
            timerState = finished.copy(
                isWorkPhase = true,
                remainingSeconds = finished.workMinutes * 60L,
                isRunning = false,
                isPaused = false,
                completedCycles = finished.completedCycles + 1
            )
        }
    }

    private fun phaseDurationSeconds(state: PomodoroTimerState): Long =
        (if (state.isWorkPhase) state.workMinutes else state.breakMinutes) * 60L

    private fun saveTimerPhase(
        ruleId: String,
        isWorkPhase: Boolean,
        durationSeconds: Long,
        ruleMinutes: Int
    ) {
        if (durationSeconds <= 0) return
        viewModelScope.launch {
            try {
                val checklist = ActionCheckList(
                    id = UUID.randomUUID().toString().replace("-", ""),
                    actionId = ruleId,
                    content = if (isWorkPhase) "work" else "break",
                    first = 0,
                    last = ruleMinutes,
                    current = (durationSeconds / 60).toInt().coerceIn(0, ruleMinutes),
                    createTime = currentRecordDateTime()
                )
                val (_, isDirty) = writeRecordDetailWithOfflineFallback(
                    offline = {
                        withContext(Dispatchers.IO) {
                            actionDatabase.markActionChecklistDirty(ruleId, checklist)
                        }
                        checklist
                    }
                )
                refreshTimerData()
                localActionCount = withContext(Dispatchers.IO) { actionDatabase.actionCount() }
                refreshPendingCount()
                message = if (isDirty) "计时记录已保存到本地，等待联网同步" else "计时记录已保存并上传"
            } catch (error: Exception) {
                message = "计时记录保存失败：${error.message ?: "未知错误"}"
            }
        }
    }

    private suspend fun refreshTimerData() {
        val data = withContext(Dispatchers.IO) {
            actionDatabase.allActions("timer").filter(ActionRecord::isTimerRule) to
                activeTimerRuleId?.let(actionDatabase::timerDailyStatistics).orEmpty()
        }
        timerRules = data.first
        timerDailyStats = data.second
    }

    private fun createTimerNotificationChannel() {
        val alarmSound = RingtoneManager.getDefaultUri(RingtoneManager.TYPE_ALARM)
            ?: throw IllegalStateException("系统未提供默认闹钟铃声")
        val alarmAudioAttributes = AudioAttributes.Builder()
            .setUsage(AudioAttributes.USAGE_ALARM)
            .setContentType(AudioAttributes.CONTENT_TYPE_SONIFICATION)
            .build()
        notificationManager.createNotificationChannel(
            NotificationChannel(
                TIMER_NOTIFICATION_CHANNEL,
                "番茄钟提醒",
                NotificationManager.IMPORTANCE_HIGH
            ).apply {
                description = "番茄钟专注和休息阶段结束提醒"
                setSound(alarmSound, alarmAudioAttributes)
                enableVibration(true)
            }
        )
    }

    private fun notifyTimer(title: String, text: String) {
        if (
            Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU &&
            getApplication<Application>().checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) !=
            PackageManager.PERMISSION_GRANTED
        ) {
            message = "阶段已结束；请开启通知权限以接收番茄钟提醒"
            return
        }
        val builder = Notification.Builder(getApplication(), TIMER_NOTIFICATION_CHANNEL)
        val notification = builder
            .setSmallIcon(android.R.drawable.ic_lock_idle_alarm)
            .setContentTitle(title)
            .setContentText(text)
            .setCategory(Notification.CATEGORY_ALARM)
            .setAutoCancel(true)
            .build()
        notificationManager.notify(TIMER_NOTIFICATION_ID, notification)
    }

    fun syncAllData() {
        if (api.baseUrl().isBlank()) return
        perform {
            syncMutex.withLock {
                syncEngine.synchronize(
                    readPendingChanges = {
                        withContext(Dispatchers.IO) { actionDatabase.pendingChanges() }
                    },
                    pushChange = ::pushPendingChange,
                    pullChanges = ::downloadIncrementalChanges
                )
                refreshPendingCount()
            }
        }
    }

    fun fullSyncAllData() {
        if (api.baseUrl().isBlank()) {
            message = "请先配置服务端地址"
            return
        }
        perform {
            syncMutex.withLock {
                syncEngine.synchronize(
                    readPendingChanges = {
                        withContext(Dispatchers.IO) { actionDatabase.pendingChanges() }
                    },
                    pushChange = ::pushPendingChange,
                    pullChanges = ::downloadFullSnapshot
                )
                refreshPendingCount()
            }
        }
    }

    fun syncAllActions() = syncAllData()

    private suspend fun downloadIncrementalChanges() {
        downloadChanges(forceFullSnapshot = false)
    }

    private suspend fun downloadFullSnapshot() {
        downloadChanges(forceFullSnapshot = true)
    }

    private suspend fun downloadChanges(forceFullSnapshot: Boolean) {
        val cursors = if (forceFullSnapshot) {
            emptyMap()
        } else {
            withContext(Dispatchers.IO) {
                listOf(
                    "actions", "commands", "photos", "photo_albums",
                    "smart_albums", "recommendations", "types"
                ).associateWith(actionDatabase::lastSyncedAt)
            }
        }
        val exported = coroutineScope {
            val actions = async {
                api.exportAllActions(cursors["actions"]).map { exportedAction ->
                    if (exportedAction.record.type != "habit") {
                        exportedAction
                    } else {
                        val habit = api.findHabitRecord(exportedAction.record.id)
                        exportedAction.copy(
                            record = habit.action,
                            checklists = habit.checkLists,
                            habit = habit.habit
                        )
                    }
                }
            }
            val commands = async { api.exportAllCommands(cursors["commands"]) }
            val types = async { api.actionTypes() }
            val photos = async { api.exportAllPhotos(cursors["photos"]) }
            val recommendations = async { api.recommendations(cursors["recommendations"]) }
            ExportData(
                actions.await(),
                commands.await(),
                types.await(),
                photos.await(),
                recommendations.await()
            )
        }

        val nextCursors = mapOf(
            "actions" to maxOfNotNull(
                cursors["actions"],
                exported.actions.flatMap { action ->
                    listOf(action.record.updateTime) +
                        action.comments.map { it.updateTime } +
                        action.checklists.map { it.updateTime } +
                        listOf(action.habit?.updateTime)
                }
            ),
            "commands" to maxOfNotNull(cursors["commands"], exported.commands.map { it.updateTime }),
            "photos" to maxOfNotNull(
                cursors["photos"],
                exported.photos.albums.map { it.updateTime } +
                    exported.photos.photos.map { it.updateTime } +
                    exported.photos.smartAlbums.map { it.updateTime }
            ),
            "recommendations" to maxOfNotNull(
                cursors["recommendations"], exported.recommendations.map { it.updateTime }
            ),
            "types" to maxOfNotNull(cursors["types"], exported.types.types.map { it.createTime })
        ).mapNotNull { (dataset, cursor) -> cursor?.let { dataset to it } }.toMap()
        val fullSnapshotDatasets = buildSet {
            if (cursors["actions"] == null) add("actions")
            if (cursors["commands"] == null) add("commands")
            if (cursors["photos"] == null) {
                add("photos")
                add("photo_albums")
                add("smart_albums")
            }
            if (cursors["recommendations"] == null) add("recommendations")
        }
        withContext(Dispatchers.IO) {
            actionDatabase.replaceExportData(
                actions = exported.actions,
                commands = exported.commands,
                actionTypes = exported.types,
                photos = exported.photos,
                recommendations = exported.recommendations,
                syncedAt = nextCursors,
                fullSnapshotDatasets = fullSnapshotDatasets,
                forceFullSnapshot = forceFullSnapshot
            )
            localActionCount = actionDatabase.actionCount()
            localNoteCount = actionDatabase.noteCount()
            lastActionSync = actionDatabase.lastSyncedAt()
            lastTypeSync = actionDatabase.lastSyncedAt("types")
            pendingChangeCount = actionDatabase.pendingChangeCount()
            recordCategories = actionDatabase.actionCategories()
            timerRules = actionDatabase.allActions("timer").filter(ActionRecord::isTimerRule)
            timerDailyStats = activeTimerRuleId
                ?.let(actionDatabase::timerDailyStatistics)
                .orEmpty()
        }
        recommendedIds = withContext(Dispatchers.IO) {
            actionDatabase.recommendations().map { it.dataId }.toSet()
        }
        loadTodayActions()
        val syncType = if (forceFullSnapshot) "全量" else "增量"
        Log.i(
            "Sync",
            "${syncType}同步完成：行动 ${exported.actions.size} 条、命令 ${exported.commands.size} 条、照片 ${exported.photos.photos.size} 张"
        )
    }

    private fun maxOfNotNull(previous: String?, updates: List<String?>): String? =
        (updates.filterNotNull() + listOfNotNull(previous)).maxOrNull()

    private suspend fun <T> writeWithOfflineFallback(
        offline: suspend () -> T
    ): Pair<T, Boolean> = syncMutex.withLock {
        val localChange = offline()
        try {
            syncEngine.synchronize(
                readPendingChanges = {
                    withContext(Dispatchers.IO) { actionDatabase.pendingChanges() }
                },
                pushChange = ::pushPendingChange,
                pullChanges = ::downloadIncrementalChanges
            )
            localChange to false
        } catch (error: Exception) {
            Log.d("API", "call server error: $error")
            val pending = withContext(Dispatchers.IO) { actionDatabase.pendingChangeCount() }
            if ((error !is IOException && (error !is ServerResponseException || !error.isRetryable)) ||
                pending == 0
            ) {
                throw error
            }
            localChange to true
        }
    }

    private suspend fun <T> writeRecordDetailWithOfflineFallback(
        offline: suspend () -> T
    ): Pair<T, Boolean> = syncMutex.withLock {
        val localChange = offline()
        try {
            syncEngine.synchronize(
                readPendingChanges = {
                    withContext(Dispatchers.IO) { actionDatabase.pendingChanges() }
                },
                pushChange = ::pushPendingChange,
                pullChanges = ::downloadIncrementalChanges
            )
            localChange to false
        } catch (error: Exception) {
            Log.d("API", "save record detail error: $error")
            val pending = withContext(Dispatchers.IO) { actionDatabase.pendingChangeCount() }
            if ((error !is IOException && (error !is ServerResponseException || !error.isRetryable)) ||
                pending == 0
            ) {
                throw error
            }
            localChange to true
        }
    }

    private suspend fun writeDeleteWithOfflineFallback(
        offline: suspend () -> Unit
    ): Boolean = syncMutex.withLock {
        offline()
        try {
            syncEngine.synchronize(
                readPendingChanges = {
                    withContext(Dispatchers.IO) { actionDatabase.pendingChanges() }
                },
                pushChange = ::pushPendingChange,
                pullChanges = ::downloadIncrementalChanges
            )
            false
        } catch (error: Exception) {
            val pending = withContext(Dispatchers.IO) { actionDatabase.pendingChangeCount() }
            if ((error !is IOException && (error !is ServerResponseException || !error.isRetryable)) ||
                pending == 0
            ) {
                throw error
            }
            true
        }
    }

    private suspend fun retryPendingChanges() {
        if (api.baseUrl().isBlank()) {
            refreshPendingCount()
            return
        }
        try {
            syncMutex.withLock {
                syncEngine.synchronize(
                    readPendingChanges = {
                        withContext(Dispatchers.IO) { actionDatabase.pendingChanges() }
                    },
                    pushChange = ::pushPendingChange,
                    pullChanges = ::downloadIncrementalChanges
                )
                refreshPendingCount()
            }
        } catch (error: Exception) {
            refreshPendingCount()
            message = if (pendingChangeCount > 0) {
                "待同步修改上传失败，$pendingChangeCount 条仍保存在本地：${error.message ?: "连接失败"}"
            } else {
                "增量下载失败：${error.message ?: "连接失败"}"
            }
        }
    }

    private suspend fun pushPendingChange(change: net.cofcool.sourcebox.data.PendingChange) {
        var savedRecommendation: RecommendRecord? = null
        when (change.entity to change.operation) {
            "command" to "save" -> api.saveCommand(
                change.command ?: throw IllegalStateException("待同步命令缺少字段")
            )
            "command" to "delete" -> api.deleteCommand(change.entityId)
            "photo_album" to "album_save" ->
                api.savePhotoAlbum(change.photoAlbum ?: throw IllegalStateException("待同步相册缺少字段"))
            "photo_album" to "album_delete" -> api.deletePhotoAlbum(change.entityId)
            "photo" to "photo_trash" -> api.trashPhoto(change.entityId)
            "photo" to "photo_restore" -> api.restorePhoto(change.entityId)
            "action" to "save" ->
                api.saveAction(change.action ?: throw IllegalStateException("待同步行动缺少字段"))
            "action" to "delete" -> api.deleteAction(change.entityId)
            "action" to "habit_save" -> {
                val action = change.action ?: throw IllegalStateException("待同步习惯缺少行动字段")
                val habit = change.habit ?: throw IllegalStateException("待同步习惯缺少定义字段")
                api.saveHabit(HabitRecord(action, habit, change.checklists))
            }
            "action" to "habit_value" -> {
                val checklist = change.checklist ?: throw IllegalStateException("待同步习惯记录缺少字段")
                api.saveHabitValue(change.entityId, checklist.copy(content = ""))
            }
            "action" to "habit_delete" -> api.deleteHabit(change.entityId)
            "action" to "comment" -> {
                val comment = change.comments.firstOrNull()
                    ?: throw IllegalStateException("待同步回复缺少字段")
                api.addRecordComment(change.entityId, comment)
            }
            "action" to "checklist_save" -> {
                val checklist = change.checklist ?: throw IllegalStateException("待同步 Checklist 缺少字段")
                api.saveRecordChecklist(change.entityId, checklist)
            }
            "action" to "checklist_delete" ->
                api.deleteRecordChecklist(change.targetId ?: throw IllegalStateException("待删除 Checklist 缺少 ID"))
            "recommendation" to "save" ->
                savedRecommendation = api.recommendAction(change.entityId)
            "recommendation" to "delete" -> api.cancelRecommendation(change.entityId)
            else -> throw IllegalStateException(
                "无法处理待同步操作：${change.entity}/${change.operation}"
            )
        }
        withContext(Dispatchers.IO) {
            actionDatabase.completePendingChange(change, savedRecommendation)
        }
    }
    private suspend fun refreshPendingCount() {
        pendingChangeCount = withContext(Dispatchers.IO) { actionDatabase.pendingChangeCount() }
    }

    fun runTool(tool: ToolInfo, values: Map<String, String>) {
        lastToolOutput = ""
        perform(
            action = {
            val missing = tool.arguments.firstOrNull { it.required && values[it.key].isNullOrBlank() }
            require(missing == null) { "请填写必填参数：${missing?.key}" }
            val output = api.executeTool(tool.id, values)
            message = "工具执行完成"
            output
            },
            onSuccess = { lastToolOutput = it }
        )
    }

    fun refreshNotes() = perform {
        notes = withContext(Dispatchers.IO) { actionDatabase.notes() }
    }

    fun saveNote(note: NoteRecord) = perform {
        val prepared = note.copy(
            id = note.id.ifBlank { UUID.randomUUID().toString() },
            date = currentRecordDateTime(),
            state = "NORMAL"
        )
        withContext(Dispatchers.IO) { actionDatabase.saveNote(prepared) }
        notes = withContext(Dispatchers.IO) { actionDatabase.notes() }
        localNoteCount = withContext(Dispatchers.IO) { actionDatabase.noteCount() }
        message = "便笺已保存到本地"
    }

    fun deleteNote(id: String) = perform {
        withContext(Dispatchers.IO) { actionDatabase.deleteNote(id) }
        notes = withContext(Dispatchers.IO) { actionDatabase.notes() }
        localNoteCount = withContext(Dispatchers.IO) { actionDatabase.noteCount() }
        message = "便笺已从本地删除"
    }

    fun refreshTodos(query: String = "", page: Int = 1, state: String = "todo") = perform {
        require(page > 0) { "页码必须大于 0" }
        currentTodoQuery = query
        currentTodoPage = page
        currentTodoState = state
        loadTodos(query, page, state)
    }

    private suspend fun loadTodos(query: String, page: Int, state: String) {
        val actionQuery = buildString {
            append("state=$state")
            if (query.isNotBlank()) append("&name=${java.net.URLEncoder.encode(query, "UTF-8")}")
        }
        val result = withContext(Dispatchers.IO) {
            actionDatabase.actions("todo", actionQuery, page, 16)
        }
        todos = result.take(15).map { it.toTodoRecord() }
        todoHasNextPage = result.size > 15
    }

    fun addTodo(name: String, remark: String) = perform {
        require(name.isNotBlank()) { "待办名称不能为空" }
        val now = currentRecordDateTime()
        val pendingAction = ActionRecord(
            id = UUID.randomUUID().toString().replace("-", ""),
            name = name.trim(),
            remark = remark.trim(),
            state = "todo",
            type = "todo",
            start = now,
            end = now,
            createTime = now
        )
        val (saved, isDirty) = writeWithOfflineFallback(
            offline = {
                withContext(Dispatchers.IO) { actionDatabase.markActionDirty(pendingAction) }
                pendingAction
            }
        )
        localActionCount = withContext(Dispatchers.IO) { actionDatabase.actionCount() }
        refreshPendingCount()
        loadTodos(currentTodoQuery, currentTodoPage, currentTodoState)
        loadTodayActions()
        message = if (isDirty) "待办已添加到本地，等待联网同步" else "待办已添加"
    }

    fun createTodo(todo: TodoRecord, onCreated: () -> Unit = {}) = perform(
        onSuccess = { (_, isDirty) ->
            refreshPendingCount()
            loadTodos(currentTodoQuery, currentTodoPage, currentTodoState)
            loadTodayActions()
            message = if (isDirty) "待办已添加到本地，等待联网同步" else "待办已添加"
            onCreated()
        }
    ) {
        require(todo.name.isNotBlank()) { "待办名称不能为空" }
        val now = currentRecordDateTime()
        val pendingAction = todo.toActionRecord().copy(
            id = UUID.randomUUID().toString().replace("-", ""),
            name = todo.name.trim(),
            state = "todo",
            type = "todo",
            start = todo.start ?: now,
            end = todo.end,
            createTime = now
        )
        val (saved, isDirty) = writeWithOfflineFallback(
            offline = {
                withContext(Dispatchers.IO) { actionDatabase.markActionDirty(pendingAction) }
                pendingAction
            }
        )
        localActionCount = withContext(Dispatchers.IO) { actionDatabase.actionCount() }
        saved.toTodoRecord() to isDirty
    }

    fun completeTodo(todo: TodoRecord) = perform {
        val current = withContext(Dispatchers.IO) { actionDatabase.actionDetails(todo.id) }
            ?.record ?: todo.toActionRecord()
        val updatedLocal = current.copy(
            state = "done",
            end = currentRecordDateTime()
        )
        val (updated, isDirty) = writeWithOfflineFallback(
            offline = {
                withContext(Dispatchers.IO) { actionDatabase.markActionDirty(updatedLocal) }
                updatedLocal
            }
        )
        localActionCount = withContext(Dispatchers.IO) { actionDatabase.actionCount() }
        refreshPendingCount()
        loadTodos(currentTodoQuery, currentTodoPage, currentTodoState)
        loadTodayActions()
        message = if (isDirty) "待办已在本地完成，等待联网同步" else "待办已完成"
    }

    fun saveTodo(todo: TodoRecord, onSaved: () -> Unit = {}) = perform(
        onSuccess = { (_, isDirty) ->
            loadTodos(currentTodoQuery, currentTodoPage, currentTodoState)
            loadTodayActions()
            message = if (isDirty) "待办已保存到本地，等待联网同步" else "待办已保存"
            onSaved()
        }
    ) {
        require(todo.name.isNotBlank()) { "待办名称不能为空" }
        val current = withContext(Dispatchers.IO) { actionDatabase.actionDetails(todo.id) }
            ?.record ?: todo.toActionRecord()
        val updatedLocal = current.copy(
            name = todo.name.trim(),
            state = todo.state,
            remark = todo.remark?.trim()?.ifBlank { null },
            start = todo.start,
            end = todo.end,
            category = todo.category,
            refs = todo.refs
        )
        val (saved, isDirty) = writeWithOfflineFallback(
            offline = {
                withContext(Dispatchers.IO) { actionDatabase.markActionDirty(updatedLocal) }
                updatedLocal
            }
        )
        refreshPendingCount()
        saved.toTodoRecord() to isDirty
    }

    fun refreshCommands(query: String = "") = perform {
        commands = withContext(Dispatchers.IO) { actionDatabase.commands(query) }
    }

    fun saveCommand(command: CommandRecord) = perform {
        require(command.cmd.isNotBlank()) { "命令内容不能为空" }
        val prepared = command.withStableId()
        val (saved, isDirty) = writeWithOfflineFallback(
            offline = {
                withContext(Dispatchers.IO) { actionDatabase.markCommandDirty(prepared) }
                prepared
            }
        )
        commands = withContext(Dispatchers.IO) { actionDatabase.commands("") }
        refreshPendingCount()
        message = if (isDirty) "命令已保存到本地，等待联网同步" else "命令已保存"
    }

    fun deleteCommand(id: String) = perform {
        val isDirty = writeDeleteWithOfflineFallback {
            withContext(Dispatchers.IO) { actionDatabase.markCommandDeleted(id) }
        }
        commands = withContext(Dispatchers.IO) { actionDatabase.commands("") }
        refreshPendingCount()
        message = if (isDirty) "命令已在本地删除，等待联网同步" else "命令已删除"
    }

    fun refreshRecords(
        query: String = "",
        page: Int = 1,
        category: String? = null,
        label: String? = null,
        state: String? = null,
        startYear: Int? = null,
        endYear: Int? = null
    ) = perform {
        val filters = buildList {
            query.takeIf(String::isNotBlank)?.let {
                if (it.startsWith("#")) {
                    add("label=${java.net.URLEncoder.encode(it.substring(1), "UTF-8")}")
                } else {
                    add("name=${java.net.URLEncoder.encode(it, "UTF-8")}")
                }
            }
            category?.let { add("category=${java.net.URLEncoder.encode(it, "UTF-8")}") }
            label?.let { add("label=${java.net.URLEncoder.encode(it, "UTF-8")}") }
            state?.let { add("state=${java.net.URLEncoder.encode(it, "UTF-8")}") }
            startYear?.let { add("startYear=$it") }
            endYear?.let { add("endYear=$it") }
        }
        val localQuery = filters.joinToString("&")
        val result = withContext(Dispatchers.IO) {
            actionDatabase.actions("record", localQuery, page, 16)
        }
        records = result.take(15)
        recordHasNextPage = result.size > 15
    }

    fun refreshHabits(query: String = "", state: String? = "doing") {
        currentHabitQuery = query
        currentHabitState = state.orEmpty()
        val requestId = ++habitRefreshRequestId
        perform {
            val exports = withContext(Dispatchers.IO) {
                actionDatabase.allHabitExports(query, state)
            }
            if (requestId == habitRefreshRequestId) {
                habits = exports.map { it.record }
                habitExports = exports.associateBy { it.record.id }
            }
        }
    }

    fun refreshBooks(query: String = "", category: String = "", page: Int = 1) = perform {
        require(page > 0) { "页码必须大于 0" }
        val filters = buildList {
            query.trim().takeIf(String::isNotBlank)?.let {
                add("name=${java.net.URLEncoder.encode(it, "UTF-8")}")
            }
            category.takeIf(String::isNotBlank)?.let {
                add("category=${java.net.URLEncoder.encode(it, "UTF-8")}")
            }
        }.joinToString("&")
        val result = withContext(Dispatchers.IO) {
            actionDatabase.actions("book", filters, page, 16)
        }
        books = result.take(15)
        bookHasNextPage = result.size > 15
    }

    fun refreshActionSearchOptions(type: String?) = perform {
        val options = withContext(Dispatchers.IO) {
            actionDatabase.actionSearchCategories(type) to actionDatabase.actionSearchStates(type)
        }
        actionSearchCategories = options.first
        actionSearchStates = options.second
    }

    fun clearActionSearchResults() {
        actionSearchResults = emptyList()
    }

    fun searchActions(
        type: String?,
        category: String?,
        state: String?,
        startFrom: String?,
        startTo: String?,
        endFrom: String?,
        endTo: String?,
        query: String,
        sortField: String,
        sortAscending: Boolean
    ) = perform {
        actionSearchResults = withContext(Dispatchers.IO) {
            actionDatabase.searchActions(
                type,
                category,
                state,
                startFrom,
                startTo,
                endFrom,
                endTo,
                query,
                sortField,
                sortAscending
            )
        }
    }

    fun createHabit(
        name: String,
        category: String,
        note: String,
        freqNum: Int,
        freqDen: Int,
        unit: String,
        question: String,
        targetValue: Int?,
        targetType: String?,
        onCreated: () -> Unit = {}
    ) = perform(
        onSuccess = { (_, isDirty) ->
            val exports = withContext(Dispatchers.IO) {
                actionDatabase.allHabitExports(currentHabitQuery, currentHabitState)
            }
            habits = exports.map { it.record }
            habitExports = exports.associateBy { it.record.id }
            localActionCount = withContext(Dispatchers.IO) { actionDatabase.actionCount() }
            message = if (isDirty) "习惯已保存到本地，等待联网同步" else "习惯已创建"
            onCreated()
        }
    ) {
        require(name.isNotBlank()) { "习惯名称不能为空" }
        require(category == "check" || category == "value") { "习惯类别无效" }
        require(freqNum > 0 && freqDen > 0) { "习惯频率必须是正整数" }
        if (category == "value") {
            require(targetValue != null) { "数值习惯必须设置目标值" }
            require(targetType == "AtLeast" || targetType == "AtMost") { "目标类型无效" }
        }
        val now = currentRecordDateTime()
        val action = ActionRecord(
            id = UUID.randomUUID().toString().replace("-", ""),
            name = name.trim(),
            type = "habit",
            state = "doing",
            category = category,
            remark = note.trim().ifBlank { null },
            start = now,
            createTime = now
        )
        val definition = HabitDefinition(
            category = category,
            note = note.trim().ifBlank { null },
            unit = if (category == "value") unit.trim().ifBlank { null } else null,
            freqNum = freqNum,
            freqDen = freqDen,
            question = if (category == "check") question.trim().ifBlank { null } else null,
            targetValue = if (category == "value") targetValue else null,
            targetType = if (category == "value") targetType else null,
            createTime = now
        )
        val habitRecord = HabitRecord(action, definition)
        writeWithOfflineFallback(
            offline = {
                withContext(Dispatchers.IO) { actionDatabase.markHabitDirty(habitRecord) }
                action
            }
        )
    }

    fun loadHabitDetails(action: ActionRecord) = perform {
        habitRecordDetails = null
        val local = withContext(Dispatchers.IO) { actionDatabase.actionDetails(action.id) }
        habitRecordDetails = if (local?.habit != null) {
            HabitRecord(local.record, local.habit, local.checklists)
        } else {
            api.findHabitRecord(action.id).also { details ->
                withContext(Dispatchers.IO) { actionDatabase.cacheHabitRecord(details) }
            }
        }
    }

    fun saveHabitDetails(habit: HabitRecord) = perform(
        onSuccess = { (saved, isDirty, prepared) ->
            habitRecordDetails = prepared.copy(action = saved)
            habits = habits.map { if (it.id == saved.id) saved else it }
            val existing = habitExports[saved.id] ?: ActionExport(saved)
            habitExports = habitExports + (saved.id to existing.copy(
                record = saved,
                checklists = prepared.checkLists,
                habit = prepared.habit
            ))
            message = if (isDirty) "习惯修改已保存到本地，等待联网同步" else "习惯修改已保存"
        }
    ) {
        require(habit.action.name.isNotBlank()) { "习惯名称不能为空" }
        require(habit.habit.category == "check" || habit.habit.category == "value") { "习惯类别无效" }
        require((habit.habit.freqNum ?: 0) > 0 && (habit.habit.freqDen ?: 0) > 0) { "习惯频率必须是正整数" }
        if (habit.habit.category == "value") {
            require(habit.habit.targetValue != null) { "数值习惯必须设置目标值" }
            require(habit.habit.targetType == "AtLeast" || habit.habit.targetType == "AtMost") { "目标类型无效" }
        }
        val now = currentRecordDateTime()
        val prepared = habit.copy(
            action = habit.action.copy(createTime = habit.action.createTime ?: now),
            habit = habit.habit.copy(createTime = habit.habit.createTime ?: now)
        )
        val (saved, isDirty) = writeWithOfflineFallback(
            offline = {
                withContext(Dispatchers.IO) { actionDatabase.markHabitDirty(prepared) }
                prepared.action
            }
        )
        Triple(saved, isDirty, prepared)
    }

    fun saveHabitValue(actionId: String, value: Int) = perform(
        onSuccess = { (saved, isDirty) ->
            habitRecordDetails = habitRecordDetails?.let { current ->
                val savedDay = saved.createTime?.take(10)
                current.copy(
                    checkLists = current.checkLists.filterNot {
                        it.id == saved.id || (savedDay != null && it.createTime?.take(10) == savedDay)
                    } + saved
                )
            }
            habitExports = habitRecordDetails?.let { current ->
                habitExports + (actionId to ActionExport(
                    record = current.action,
                    checklists = current.checkLists,
                    habit = current.habit
                ))
            } ?: habitExports
            message = if (isDirty) "习惯记录已保存到本地，等待联网同步" else "习惯记录已保存"
        }
    ) {
        val details = habitRecordDetails ?: throw IllegalStateException("尚未加载习惯详情")
        if (details.habit.category == "check") {
            require(value == 0 || value == 1) { "打卡值只能是 0 或 1" }
        }
        writeWithOfflineFallback(
            offline = {
                withContext(Dispatchers.IO) { actionDatabase.markHabitValueDirty(actionId, value) }
            }
        )
    }

    fun refreshRecordCategories() = perform {
        recordCategories = withContext(Dispatchers.IO) { actionDatabase.actionCategories() }
        recordLabels = withContext(Dispatchers.IO) { actionDatabase.actionLabels() }
    }

    fun searchRecordCandidates(name: String) {
        val query = name.trim()
        recordCandidateQuery = query
        if (query.isBlank()) {
            recordCandidates = emptyList()
            return
        }
        viewModelScope.launch {
            val candidates = withContext(Dispatchers.IO) {
                actionDatabase.actionCandidates(query)
            }
            if (recordCandidateQuery == query) recordCandidates = candidates
        }
    }

    fun searchActionReferences(name: String, excludedActionId: String) {
        val query = name.trim()
        val searchKey = "$excludedActionId:$query"
        actionReferenceSearchKey = searchKey
        actionReferenceCandidates = emptyList()
        if (query.isBlank()) {
            return
        }
        viewModelScope.launch {
            val candidates = withContext(Dispatchers.IO) {
                actionDatabase.searchActionReferences(query, excludedActionId)
            }
            if (actionReferenceSearchKey == searchKey) {
                actionReferenceCandidates = candidates
            }
        }
    }

    fun rememberActionReference(action: ActionRecord) {
        actionReferenceNames = actionReferenceNames + (action.id to action.name)
    }

    fun deleteHabit(actionId: String, onDeleted: () -> Unit = {}) = perform(
        onSuccess = { isDirty ->
            habits = habits.filterNot { it.id == actionId }
            habitExports = habitExports - actionId
            habitRecordDetails = null
            localActionCount = withContext(Dispatchers.IO) { actionDatabase.actionCount() }
            refreshPendingCount()
            message = if (isDirty) "习惯删除已保存到本地，等待联网同步" else "习惯已删除"
            onDeleted()
        }
    ) {
        writeDeleteWithOfflineFallback(
            offline = { withContext(Dispatchers.IO) { actionDatabase.markHabitDeleted(actionId) } }
        )
    }

    fun loadRecordDetails(record: ActionRecord) = perform {
        val details = withContext(Dispatchers.IO) {
            actionDatabase.actionDetails(record.id)
                ?: throw IllegalStateException("本地找不到行动记录：${record.id}，请先同步数据")
        }
        recordComments = details.comments
        recordChecklists = details.checklists
        actionReferenceNames = withContext(Dispatchers.IO) {
            actionDatabase.actionReferenceNames(record.refs)
        }
        actionReferenceCandidates = emptyList()
        actionReferenceSearchKey = ""
    }

    fun createRecord(
        name: String,
        query: String,
        page: Int,
        category: String? = null,
        label: String? = null,
        copySource: ActionRecord? = null,
        onCreated: () -> Unit = {}
    ) = perform(
        onSuccess = {
            savedRecord = it.first
            refreshRecords(query, page, category, label)
            message = if (it.second) "记录已添加到本地，等待联网同步" else "记录已添加"
            onCreated()
        }
    ) {
        require(name.isNotBlank()) { "记录名称不能为空" }
        val now = currentRecordDateTime()
        val copyRecordFields = copySource?.type == "record"
        val pendingRecord = ActionRecord(
            id = UUID.randomUUID().toString().replace("-", ""),
            name = name.trim(),
            type = "record",
            category = copySource?.takeIf { copyRecordFields }?.category,
            labels = copySource?.takeIf { copyRecordFields }?.labels.orEmpty(),
            refs = copySource?.id?.let { "action:$it" },
            remark = copySource?.takeIf { copyRecordFields }?.remark,
            start = now,
            createTime = now
        )
        val (saved, isDirty) = writeWithOfflineFallback(
            offline = {
                withContext(Dispatchers.IO) { actionDatabase.markActionDirty(pendingRecord) }
                pendingRecord
            }
        )
        localActionCount = withContext(Dispatchers.IO) { actionDatabase.actionCount() }
        refreshPendingCount()
        saved to isDirty
    }

    fun saveRecord(
        record: ActionRecord,
        query: String,
        page: Int,
        category: String? = null,
        label: String? = null
    ) = perform(
        onSuccess = {
            savedRecord = it.first
            refreshRecords(query, page, category, label)
            message = if (it.second) "记录已保存到本地，等待联网同步" else "记录已保存"
        }
    ) {
        require(record.name.isNotBlank()) { "记录名称不能为空" }
        val prepared = record.copy(
            type = "record",
            labels = record.labels.orEmpty(),
            createTime = record.createTime ?: currentRecordDateTime()
        )
        val (saved, isDirty) = writeWithOfflineFallback(
            offline = {
                withContext(Dispatchers.IO) { actionDatabase.markActionDirty(prepared) }
                prepared
            }
        )
        localActionCount = withContext(Dispatchers.IO) { actionDatabase.actionCount() }
        refreshPendingCount()
        saved to isDirty
    }

    fun addRecordComment(actionId: String, content: String) = perform(
        onSuccess = {
            recordComments = recordComments + it.first
            message = if (it.second) "回复已保存到本地，等待联网同步" else "回复已添加"
        }
    ) {
        require(content.isNotBlank()) { "回复内容不能为空" }
        val comment = ActionComment(
            id = UUID.randomUUID().toString().replace("-", ""),
            actionId = actionId,
            content = content.trim(),
            createTime = currentRecordDateTime()
        )
        val (saved, isDirty) = writeRecordDetailWithOfflineFallback(
            offline = {
                withContext(Dispatchers.IO) { actionDatabase.markActionCommentDirty(actionId, comment) }
                comment
            }
        )
        refreshPendingCount()
        saved to isDirty
    }

    fun editRecordComment(comment: ActionComment, content: String) = perform(
        onSuccess = { (saved, isDirty) ->
            recordComments = recordComments.map { if (it.id == saved.id) saved else it }
            message = if (isDirty) "回复已在本地修改，等待联网同步" else "回复已修改"
        }
    ) {
        require(content.isNotBlank()) { "回复内容不能为空" }
        val updated = comment.copy(
            content = content.trim(),
            updateTime = currentRecordDateTime()
        )
        val (saved, isDirty) = writeRecordDetailWithOfflineFallback(
            offline = {
                withContext(Dispatchers.IO) {
                    actionDatabase.markActionCommentDirty(comment.actionId, updated)
                }
                updated
            }
        )
        refreshPendingCount()
        saved to isDirty
    }

    fun saveRecordChecklist(actionId: String, checklist: ActionCheckList) = perform(
        onSuccess = { (saved, isDirty) ->
            recordChecklists = recordChecklists.map { if (it.id == saved.id) saved else it }
            if (recordChecklists.none { it.id == saved.id }) recordChecklists = recordChecklists + saved
            message = if (isDirty) "Checklist 已保存到本地，等待联网同步" else "Checklist 已保存"
        }
    ) {
        require(checklist.content.isNotBlank()) { "Checklist 名称不能为空" }
        require(checklist.first <= checklist.current && checklist.current <= checklist.last) {
            "当前值必须在开始和结束范围内"
        }
        val prepared = checklist.copy(
            id = checklist.id.ifBlank { UUID.randomUUID().toString().replace("-", "") },
            actionId = actionId,
            createTime = checklist.createTime ?: currentRecordDateTime()
        )
        val (saved, isDirty) = writeRecordDetailWithOfflineFallback(
            offline = {
                withContext(Dispatchers.IO) {
                    actionDatabase.markActionChecklistDirty(actionId, prepared)
                }
                prepared
            }
        )
        refreshPendingCount()
        Pair(saved, isDirty)
    }

    fun deleteRecordChecklist(id: String) = perform {
        val isDirty = writeDeleteWithOfflineFallback(
            offline = {
                withContext(Dispatchers.IO) { actionDatabase.markActionChecklistDeleted(id) }
            }
        )
        recordChecklists = recordChecklists.filterNot { it.id == id }
        refreshPendingCount()
        message = if (isDirty) "Checklist 已在本地删除，等待联网同步" else "Checklist 已删除"
    }

    fun saveConnection(url: String, user: String, secret: String) {
        api.saveConnection(url, user, secret)
        baseUrl = api.baseUrl()
        username = api.username()
        password = api.password()
        refreshTools()
        syncAllData()
    }

    fun photoDiskCacheSizeMb(): Int = api.photoDiskCacheSizeMb()

    fun savePhotoDiskCacheSizeMb(sizeMb: Int) {
        api.savePhotoDiskCacheSizeMb(sizeMb)
    }

    private fun <T> perform(onSuccess: suspend (T) -> Unit = {}, action: suspend () -> T) {
        viewModelScope.launch {
            busy = true
            try {
                onSuccess(action())
            } catch (error: Exception) {
                message = error.message ?: "操作失败"
            } finally {
                busy = false
            }
        }
    }

    var lastToolOutput by mutableStateOf("")
        private set

    override fun onCleared() {
        timerJob?.cancel()
        connectivityManager.unregisterNetworkCallback(networkCallback)
        actionDatabase.close()
        super.onCleared()
    }

    private fun currentRecordDateTime(): String =
        java.time.LocalDateTime.now()
            .format(java.time.format.DateTimeFormatter.ofPattern("yyyy-MM-dd HH:mm:ss"))

    private fun ActionRecord.toTodoRecord() = TodoRecord(
        id = id,
        name = name,
        state = state,
        remark = remark,
        type = type,
        category = category,
        refs = refs,
        start = start,
        end = end,
        createTime = createTime
    )

    private fun TodoRecord.toActionRecord() = ActionRecord(
        id = id,
        name = name,
        state = state,
        remark = remark,
        type = type,
        category = category,
        refs = refs,
        start = start,
        end = end,
        createTime = createTime
    )

    private fun CommandRecord.withStableId() = copy(
        id = id ?: alias?.takeIf(String::isNotBlank) ?: cmd.md5()
    )

    private fun String.md5(): String =
        MessageDigest.getInstance("MD5")
            .digest(toByteArray(StandardCharsets.UTF_8))
            .joinToString("") { "%02x".format(it) }
}
