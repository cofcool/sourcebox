package net.cofcool.sourcebox.internal;

import com.fasterxml.jackson.databind.JsonNode;
import lombok.Data;
import lombok.NoArgsConstructor;
import net.cofcool.sourcebox.Tool;
import net.cofcool.sourcebox.ToolName;
import net.cofcool.sourcebox.util.JsonUtil;
import javax.xml.XMLConstants;
import javax.xml.parsers.DocumentBuilderFactory;
import org.apache.commons.compress.archivers.zip.UnicodePathExtraField;
import org.apache.commons.compress.archivers.zip.ZipArchiveEntry;
import org.apache.commons.compress.archivers.zip.ZipArchiveOutputStream;
import org.apache.commons.compress.archivers.zip.ZipFile;
import org.apache.commons.io.FileUtils;
import org.apache.commons.io.FilenameUtils;
import org.apache.commons.lang3.StringUtils;
import org.jline.reader.LineReader;
import org.jline.reader.LineReaderBuilder;
import org.jline.terminal.Terminal;
import org.jline.terminal.TerminalBuilder;

import java.io.*;
import java.net.URLDecoder;
import java.nio.ByteOrder;
import java.nio.file.AccessDeniedException;
import java.nio.ByteBuffer;
import java.nio.channels.FileChannel;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.nio.file.Paths;
import java.nio.file.StandardOpenOption;
import java.time.Instant;
import java.time.LocalDateTime;
import java.time.ZoneId;
import java.time.format.DateTimeFormatter;
import java.util.*;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.regex.Matcher;
import java.util.regex.Pattern;
import java.util.stream.Collectors;
import java.util.stream.Stream;
import java.util.zip.ZipException;
import org.w3c.dom.Element;
import org.w3c.dom.Node;
import org.xml.sax.SAXException;

public class FileTools implements Tool {

    private final Map<String, SimpleTool> utilMap = Map.of(
        "split", new Split(),
        "count", new FileCounter(),
        "dup", new FileDuplicateParser(),
        "delete", new Delete(),
        "foreach", new Foreach(),
        "clippings2Md", new ClippingsToMd(),
        "zipMerger", new ZipMerger(),
        "genService", new GenService(),
        "link2Md", new LinkCovertTool(),
        "getRecyclePath", new GetRecycleFilePath()
    );

    @Override
    public ToolName name() {
        return ToolName.fileTools;
    }

    @Override
    public void run(Args args) throws Exception {
        var util = args.readArg("util").val();
        var outPath = args.readArg("out");

        var simpleTool = utilMap.get(util);
        var outStr = simpleTool.run(args);
        if (outPath.isPresent() && simpleTool.shouldWriteOut(args)) {
            FileUtils.writeStringToFile(new File(outPath.val()), outStr, StandardCharsets.UTF_8);
        } else {
            args.getContext().write("Output:");
            args.getContext().write(outStr);
        }
    }

    record GenService() implements SimpleTool {

        private static final Pattern SERVICE_NAME = Pattern.compile("[A-Za-z0-9][A-Za-z0-9_.@-]*");

        @Override
        public String run(Args args) throws Exception {
            if (args.getContext().runnerType() != Tool.RunnerType.CLI) {
                throw new IllegalStateException("genservice requires CLI");
            }
            try (Terminal terminal = TerminalBuilder.builder().system(true).build()) {
                var reader = LineReaderBuilder.builder()
                    .terminal(terminal)
                    .build();
                var name = readRequired(reader, "service name (without .service suffix)");
                if (name.endsWith(".service")) {
                    name = name.substring(0, name.length() - ".service".length());
                }
                if (!SERVICE_NAME.matcher(name).matches()) {
                    throw new IllegalArgumentException(
                        "service name can only contain letters, numbers, dots, underscores, @ and hyphens");
                }

                var description = readRequired(reader, "service description");
                var execStart = readRequired(reader, "execution command (ExecStart, not through shell)");
                var workingDirectory = readOptional(reader, "working directory (optional)");
                if (!workingDirectory.isBlank() && !Path.of(workingDirectory).isAbsolute()) {
                    throw new IllegalArgumentException("working directory must be an absolute path");
                }

                var registration = readChoice(reader, "registration scope (none/system/user)", "none",
                    List.of("none", "system", "user"));
                var serviceUser = registration.equals("system")
                    ? readOptional(reader, "system user to run the service (optional)")
                    : "";
                var enableAtLogin = !registration.equals("none")
                    && readYesNo(reader, "whether to enable auto-start at boot/login? [y/N]", false);
                var startNow = !registration.equals("none")
                    && readYesNo(reader, "whether to start the service now? [y/N]", false);
                var output = readChoice(reader, "output method (print/file)", "print",
                    List.of("print", "file"));
                var outputPath = output.equals("file")
                    ? Path.of(readWithDefault(reader, "save path", name + ".service")).toAbsolutePath()
                    : null;

                var unit = render(description, execStart, workingDirectory, serviceUser,
                    registration);
                var registrationPath = registrationPath(registration, name);
                if (outputPath != null
                    && (registrationPath == null || !outputPath.equals(registrationPath))) {
                    writeUnitFile(outputPath, unit, reader, true);
                }
                if (registrationPath != null) {
                    writeUnitFile(registrationPath, unit, reader, registration.equals("user"));
                    runSystemctl(registration.equals("user"), "daemon-reload");
                    if (enableAtLogin) {
                        runSystemctl(registration.equals("user"), "enable", name + ".service");
                    }
                    if (startNow) {
                        runSystemctl(registration.equals("user"), "start", name + ".service");
                    }
                }

                var result = new StringBuilder();
                if (output.equals("print")) {
                    result.append(unit);
                } else {
                    result.append("Saved service file to ").append(outputPath);
                }
                if (registrationPath != null) {
                    if (!result.isEmpty()) {
                        result.append("\n");
                    }
                    result.append("Registered service at ").append(registrationPath);
                    if (enableAtLogin) {
                        result.append("\nEnabled at startup/login");
                    }
                    if (startNow) {
                        result.append("\nStarted service");
                    }
                }
                return result.toString();
            }
        }

        private static String readRequired(LineReader reader, String prompt) {
            while (true) {
                var value = readInput(reader, prompt + ": ").trim();
                if (!value.isEmpty()) {
                    return singleLine(value, prompt);
                }
                reader.getTerminal().writer().println(prompt + " is required");
                reader.getTerminal().writer().flush();
            }
        }

        private static String readOptional(LineReader reader, String prompt) {
            var value = readInput(reader, prompt + ": ").trim();
            return value.isEmpty() ? "" : singleLine(value, prompt);
        }

        private static String readWithDefault(LineReader reader, String prompt, String defaultValue) {
            var value = readInput(reader, prompt + " [" + defaultValue + "]: ").trim();
            return value.isEmpty() ? defaultValue : value;
        }

        private static String readChoice(
            LineReader reader,
            String prompt,
            String defaultValue,
            List<String> choices
        ) {
            while (true) {
                var value = readInput(reader, prompt + " [" + defaultValue + "]: ").trim();
                if (value.isEmpty()) {
                    return defaultValue;
                }
                value = value.toLowerCase(Locale.ROOT);
                if (choices.contains(value)) {
                    return value;
                }
                reader.getTerminal().writer().println("please choose from: " + String.join("/", choices));
                reader.getTerminal().writer().flush();
            }
        }

        private static boolean readYesNo(LineReader reader, String prompt, boolean defaultValue) {
            while (true) {
                var value = readInput(reader, prompt + " ").trim().toLowerCase(Locale.ROOT);
                if (value.isEmpty()) {
                    return defaultValue;
                }
                if (Set.of("y", "yes").contains(value)) {
                    return true;
                }
                if (Set.of("n", "no").contains(value)) {
                    return false;
                }
                reader.getTerminal().writer().println("please enter y or n");
                reader.getTerminal().writer().flush();
            }
        }

        private static String readInput(LineReader reader, String prompt) {
            var value = reader.readLine(prompt);
            if (value == null) {
                throw new IllegalStateException("Interactive input ended");
            }
            return value;
        }

        private static String singleLine(String value, String field) {
            if (value.indexOf('\n') >= 0 || value.indexOf('\r') >= 0 || value.indexOf('\0') >= 0) {
                throw new IllegalArgumentException(field + " cannot contain newline or null characters");
            }
            return value;
        }

        static String render(
            String description,
            String execStart,
            String workingDirectory,
            String serviceUser,
            String registration
        ) {
            var unit = new StringBuilder("[Unit]\n")
                .append("Description=").append(escapeUnitValue(description)).append("\n\n")
                .append("[Service]\n")
                .append("Type=simple\n")
                .append("ExecStart=").append(singleLine(execStart, "ExecStart")).append('\n');
            if (!workingDirectory.isBlank()) {
                unit.append("WorkingDirectory=")
                    .append(escapeUnitValue(workingDirectory))
                    .append('\n');
            }
            if (!serviceUser.isBlank()) {
                unit.append("User=").append(escapeUnitValue(serviceUser)).append('\n');
            }
            return unit.append("\n[Install]\n")
                .append("WantedBy=")
                .append(registration.equals("system") ? "multi-user.target" : "default.target")
                .append('\n')
                .toString();
        }

        private static String escapeUnitValue(String value) {
            return singleLine(value, "unit value")
                .replace("\\", "\\\\")
                .replace("%", "%%");
        }

        private static Path registrationPath(String registration, String name) {
            return switch (registration) {
                case "system" -> Path.of("/etc/systemd/system", name + ".service");
                case "user" -> {
                    var configHome = System.getenv("XDG_CONFIG_HOME");
                    var base = configHome == null || configHome.isBlank()
                        ? Path.of(System.getProperty("user.home"), ".config")
                        : Path.of(configHome);
                    yield base.resolve("systemd/user").resolve(name + ".service").toAbsolutePath();
                }
                default -> null;
            };
        }

        private static void writeUnitFile(
            Path path,
            String unit,
            LineReader reader,
            boolean createParentDirectories
        ) throws IOException {
            if (Files.isSymbolicLink(path)) {
                throw new IllegalArgumentException("symbolic link is not allowed: " + path);
            }
            var parent = path.getParent();
            if (parent != null && createParentDirectories) {
                Files.createDirectories(parent);
            }
            if (parent != null && !Files.isDirectory(parent)) {
                throw new IllegalArgumentException("directory does not exist: " + parent);
            }
            if (Files.exists(path)
                && !readYesNo(reader, "file already exists, do you want to overwrite " + path + "? [y/N]", false)) {
                throw new IllegalStateException("operation cancelled, not overwriting existing file: " + path);
            }
            try {
                Files.writeString(
                    path,
                    unit,
                    StandardCharsets.UTF_8,
                    StandardOpenOption.CREATE,
                    StandardOpenOption.TRUNCATE_EXISTING,
                    StandardOpenOption.WRITE
                );
            } catch (AccessDeniedException e) {
                throw new AccessDeniedException(path.toString(), null,
                    "no write permission; please run as root to register system services");
            }
        }

        private static void runSystemctl(boolean userService, String... arguments) throws Exception {
            var command = new ArrayList<String>();
            command.add("systemctl");
            if (userService) {
                command.add("--user");
            }
            command.addAll(List.of(arguments));
            var process = new ProcessBuilder(command)
                .redirectErrorStream(true)
                .start();
            var output = new String(process.getInputStream().readAllBytes(), StandardCharsets.UTF_8);
            var exitCode = process.waitFor();
            if (exitCode != 0) {
                throw new IllegalStateException(
                    "Command failed (" + String.join(" ", command) + ", exit " + exitCode + ")"
                        + (output.isBlank() ? "" : ":\n" + output.stripTrailing()));
            }
        }

        @Override
        public boolean shouldWriteOut(Args args) {
            return false;
        }
    }

    private record Split() implements SimpleTool {

        @Override
        public String run(Args args) throws Exception {
            var path = args.readArg("path").val();
            var splitIdx = args.readArg("splitIdx");
            var splitChar = args.readArg("splitChar");
            var splitDirection = args.readArg("splitDirection");
            if (!splitChar.isPresent() && !splitIdx.isPresent()) {
                throw new IllegalArgumentException("splitIdx or splitChar must be specified");
            }

            return FileUtils.readLines(new File(path), StandardCharsets.UTF_8)
                .parallelStream()
                .map(s -> {
                    var i = splitIdx.isPresent() ?
                        Integer.parseInt(splitIdx.val()) : s.indexOf(splitChar.val());
                    if (i < 0 || i >= s.length()) {
                        return s;
                    } else {
                        var f = splitDirection.test(t -> t.equalsIgnoreCase("forward"));
                        return f ? s.substring(0, i) : s.substring(i);
                    }
                })
                .collect(Collectors.joining("\n"));
        }
    }

    private record Delete() implements SimpleTool {

        @Override
        public String run(Args args) throws Exception {
            var filesArg = args.readArg("path");
            var content = Files.readString(Path.of(filesArg.val()), StandardCharsets.UTF_8);
            List<String> paths;
            var jsonInput = content.stripLeading().startsWith("[");
            if (jsonInput) {
                var entries = JsonUtil.getObjectMapper().readTree(content);
                if (!entries.isArray()) {
                    throw new IllegalArgumentException("Delete JSON input must be an array");
                }
                paths = new ArrayList<>();
                for (JsonNode entry : entries) {
                    if (entry.path("delete").asBoolean(false)) {
                        var file = entry.path("file").asText();
                        if (!file.isBlank()) {
                            paths.add(file);
                        }
                    }
                }
            } else {
                paths = content.lines().toList();
            }

            var deleted = new StringBuilder();
            for (String raw : paths) {
                var path = raw.trim();
                if (path.isEmpty() || path.startsWith("#")) {
                    continue;
                }
                if (Files.deleteIfExists(Path.of(path))) {
                    if (!deleted.isEmpty()) {
                        deleted.append('\n');
                    }
                    deleted.append(path);
                }
            }
            return deleted.toString();
        }
    }

    private record Foreach() implements SimpleTool {

        private static final Pattern PLACEHOLDER = Pattern.compile("[$%](filenoext|file|order|ext)");

        @Override
        public String run(Args args) throws Exception {
            Path root = Path.of(args.readArg("path").val()).toAbsolutePath();
            if (!Files.exists(root)) {
                throw new IllegalArgumentException("Path not found: " + root);
            }

            String command = args.readArg("foreachDo").requiredVal("foreachDo must be specified");
            Pattern filter = Pattern.compile(args.readArg("filter").optVal().orElse(".*"));
            boolean folders = Boolean.parseBoolean(args.readArg("folder").optVal().orElse("false"));
            boolean dryRun = Boolean.parseBoolean(args.readArg("dry-run").optVal().orElse("true"));
            List<Path> targets;
            try (var paths = Files.walk(root, 1)) {
                targets = paths
                    .filter(path -> !folders || !path.equals(root))
                    .filter(path -> folders ? Files.isDirectory(path) : Files.isRegularFile(path))
                    .filter(path -> filter.matcher(path.getFileName().toString()).matches())
                    .toList();
            }

            StringBuilder result = new StringBuilder();
            for (int i = 0; i < targets.size(); i++) {
                Path target = targets.get(i);
                String fileName = target.getFileName().toString();
                int extensionIndex = fileName.lastIndexOf('.');
                String extension = extensionIndex > 0 ? fileName.substring(extensionIndex + 1) : "";
                String fileNameWithoutExtension = extensionIndex > 0 ? fileName.substring(0, extensionIndex) : fileName;
                String expandedCommand = expand(command, fileName, Integer.toString(i + 1),
                    fileNameWithoutExtension, extension);

                if (!result.isEmpty()) {
                    result.append('\n');
                }
                if (dryRun) {
                    result.append("dry-run: ").append(expandedCommand);
                    continue;
                }

                List<String> commandParts = splitCommand(expandedCommand);
                if (commandParts.isEmpty()) {
                    throw new IllegalArgumentException("foreachDo command must not be blank");
                }
                Path workingDirectory = target.getParent();
                Process process = new ProcessBuilder(commandParts)
                    .directory(workingDirectory.toFile())
                    .redirectInput(ProcessBuilder.Redirect.INHERIT)
                    .redirectErrorStream(true)
                    .start();
                String output = new String(process.getInputStream().readAllBytes(), StandardCharsets.UTF_8);
                int exitCode = process.waitFor();
                result.append(target).append(" (exit ").append(exitCode).append(')');
                if (!output.isBlank()) {
                    result.append('\n').append(output.stripTrailing());
                }
                if (exitCode != 0) {
                    throw new IllegalStateException(expandedCommand + " command failed for " + target + " with exit code " + exitCode);
                }
            }
            return result.toString();
        }

        private String expand(String command, String file, String order, String fileWithoutExtension, String extension) {
            Matcher matcher = PLACEHOLDER.matcher(command);
            StringBuilder expanded = new StringBuilder();
            while (matcher.find()) {
                String value = switch (matcher.group(1)) {
                    case "file" -> file;
                    case "order" -> order;
                    case "filenoext" -> fileWithoutExtension;
                    case "ext" -> extension;
                    default -> throw new IllegalStateException("Unknown placeholder: " + matcher.group(1));
                };
                matcher.appendReplacement(expanded, Matcher.quoteReplacement(quoteArgument(value)));
            }
            matcher.appendTail(expanded);
            return expanded.toString();
        }

        private String quoteArgument(String value) {
            return "'" + value.replace("'", "'\\''") + "'";
        }

        private List<String> splitCommand(String command) {
            List<String> parts = new ArrayList<>();
            StringBuilder part = new StringBuilder();
            char quote = 0;
            boolean escaped = false;
            boolean started = false;
            for (char current : command.toCharArray()) {
                if (escaped) {
                    part.append(current);
                    escaped = false;
                    started = true;
                } else if (current == '\\') {
                    escaped = true;
                } else if (quote != 0) {
                    if (current == quote) {
                        quote = 0;
                    } else {
                        part.append(current);
                    }
                    started = true;
                } else if (current == '\'' || current == '"') {
                    quote = current;
                    started = true;
                } else if (Character.isWhitespace(current)) {
                    if (started) {
                        parts.add(part.toString());
                        part.setLength(0);
                        started = false;
                    }
                } else {
                    part.append(current);
                    started = true;
                }
            }
            if (escaped || quote != 0) {
                throw new IllegalArgumentException("Unclosed escape or quote in foreachDo command");
            }
            if (started) {
                parts.add(part.toString());
            }
            return parts;
        }
    }

    private class FileCounter implements SimpleTool {

        @Override
        public String run(Args args) throws Exception {
            var filePath = args.readArg("path").val();
            var samplePath = args.readArg("samplePath").val();
            var threadSize = Integer.parseInt(args.readArg("threadSize").val());

            var strs = FileUtils.readLines(new File(samplePath), StandardCharsets.UTF_8);
            var countMap = new LinkedHashMap<String, AtomicInteger>(strs.size());
            for (String s : strs) {
                countMap.put(s, new AtomicInteger());
            }

            try (ExecutorService executor = Executors.newFixedThreadPool(threadSize)) {
                Path path = Paths.get(filePath);
                FileChannel fileChannel = FileChannel.open(path, StandardOpenOption.READ);
                long fileSize = fileChannel.size();
                long chunkSize = fileSize / threadSize;
                for (int i = 0; i < threadSize; i++) {
                    long position = i * chunkSize;
                    if (i == threadSize - 1) {
                        chunkSize = fileSize - position;
                    }
                    executor.execute(new FileReadTask(fileChannel, position, chunkSize, countMap));
                    getLogger().info("Submit task with position {0} and chunkSize {1}", position, chunkSize);
                }
                executor.shutdown();
                if (executor.awaitTermination(10, TimeUnit.MINUTES)) {
                    getLogger().debug("Close thread poll ok");
                }

                return countMap.entrySet().parallelStream()
                    .map(e -> e.getKey() + ": " + e.getValue().longValue())
                    .collect(Collectors.joining("\n"));
            } catch (IOException e) {
                throw new IllegalStateException("Count file error", e);
            }
        }
    }

    private record FileReadTask(FileChannel fileChannel, long position, long chunkSize,
                                Map<String, AtomicInteger> counter) implements Runnable {

        @Override
        public void run() {
            try {
                ByteBuffer buffer = ByteBuffer.allocate((int) chunkSize);
                fileChannel.read(buffer, position);
                buffer.flip();
                var str = new String(buffer.array(), StandardCharsets.UTF_8);
                counter.forEach((k, v) -> {
                    v.getAndAdd(StringUtils.countMatches(str, k));
                });
            } catch (IOException e) {
                throw new IllegalStateException("Read file error from " + position + " error", e);
            }
        }
    }

    record ClippingsToMd() implements Tool.SimpleTool {

        @Override
        public String run(Tool.Args args) throws Exception {
            var path = args.readArg("path").val();
            var type = ClipType.valueOf(args.readArg("clippingsToMdType").val());

            var fileContent = FileUtils.readFileToString(new File(path), StandardCharsets.UTF_8);

            var highlights = switch (type) {
                case kindle -> kindle(fileContent);
                case mrexpt -> mrexpt(fileContent);
            };

            return highlights
                .stream()
                .collect(Collectors.groupingBy(Highlight::getName))
                .entrySet()
                .stream()
                .map(e ->
                    "## " + e.getKey() + "\n\n"
                        + e.getValue().stream().map(Highlight::toString).collect(Collectors.joining("\n\n"))
                        + "\n"
                )
                .collect(Collectors.joining("\n"));
        }


        private List<Highlight> mrexpt(String fileContent) {
            var highlights = new ArrayList<Highlight>();
            try (var reader = new BufferedReader(new StringReader(fileContent))) {
                var line = "";
                var highlight = new Highlight();
                var idx = -1;
                while ((line = reader.readLine()) != null) {
                    if (idx == -1 && line.equals("#")) {
                        idx = 0;
                        continue;
                    }
                    if (idx >= 0) {
                        idx++;
                    }

                    if (idx == 3) {
                        highlight.setName(FilenameUtils.getBaseName(line));
                    }
                    if (idx == 10) {
                        highlight.setTime(LocalDateTime.ofInstant(Instant.ofEpochMilli(Long.parseLong(line)), ZoneId.systemDefault()));
                    }
                    if (idx == 11 && !line.isEmpty()) {
                        highlight.setBookmark(true);
                        highlight.setHighlight(line);
                    }
                    if (idx == 12) {
                        highlight.setComment(line);
                    }
                    if (idx == 13) {
                        idx = -1;
                        if (!highlight.isBookmark()) {
                            highlight.setHighlight(line);
                        }
                        highlights.add(highlight);

                        highlight = new Highlight();
                    }
                }

            } catch (IOException ex) {
                throw new IllegalStateException("Parsing mrexpt error", ex);
            }
            return highlights;
        }

        private List<Highlight> kindle(String fileContent) {
            return Arrays
                .stream(fileContent.split("=========="))
                .map(s -> {
                    String[] split = s.split("\n");
                    var bookName = "";
                    var content = "";
                    if (split.length == 5) {
                        bookName = split[0];
                        content = split[3];
                    } else {
                        bookName = split[1];
                        content = split[4];
                    }
                    return new Highlight(bookName, content);
                })
                .collect(Collectors.toList());
        }

        @Data
        @NoArgsConstructor
        private static class Highlight {

            static final DateTimeFormatter formatter = DateTimeFormatter.ofPattern("yyyy-MM-dd HH:mm:ss");

            String name;
            String comment;
            boolean bookmark;
            String highlight;
            LocalDateTime time;

            public Highlight(String name, String highlight) {
                this.name = name;
                this.highlight = highlight;
            }

            @Override
            public String toString() {
                var str = "* > " + highlight;
                if (bookmark) {
                    str += "(🔖)";
                }
                if (time != null) {
                    str += "(" + time.format(formatter) + ")";
                }
                if (!StringUtils.isBlank(comment)) {
                    str = str + "\n\n   * " + comment ;
                }

                return str;
            }
        }

        enum ClipType {
            kindle, mrexpt
        }
    }

    record ZipMerger() implements SimpleTool {

        private static String merge(List<Path> zipFiles, Path output) throws IOException {
            int total = 0;
            for (Path path : zipFiles) {
                try (ZipFile zip = ZipFile.builder()
                    .setPath(path)
                    .get()) {

                    Enumeration<ZipArchiveEntry> entries =
                        zip.getEntries();

                    while (entries.hasMoreElements()) {
                        ZipArchiveEntry entry = entries.nextElement();

                        if (!entry.isDirectory()) {
                            total++;
                        }
                    }
                }
            }

            int digits = Math.max(1, String.valueOf(total).length());

            var str = new StringBuilder();
            var index = 1;
            try (ZipArchiveOutputStream out = new ZipArchiveOutputStream(
                output, StandardOpenOption.CREATE_NEW, StandardOpenOption.WRITE)) {
                for (Path path : zipFiles) {
                    try (ZipFile zip = ZipFile.builder()
                        .setPath(path)
                        .get()) {

                        Enumeration<ZipArchiveEntry> entries = zip.getEntries();

                        while (entries.hasMoreElements()) {
                            ZipArchiveEntry entry = entries.nextElement();

                            if (entry.isDirectory()) {
                                continue;
                            }

                            String name = entry.getName();
                            int dot = name.lastIndexOf('/');
                            String fileName = name.substring(dot + 1);

                            int extIndex = fileName.lastIndexOf('.');
                            String extension = extIndex > 0
                                ? fileName.substring(extIndex)
                                : "";

                            String newName = String.format(Locale.ROOT, "%0" + digits + "d%s", index++, extension);

                            ZipArchiveEntry newEntry = new RenamedZipArchiveEntry(entry, newName);

                            try (InputStream raw = zip.getRawInputStream(entry)) {
                                if (raw == null) {
                                    throw new IOException("read error: " + name);
                                }
                                out.addRawArchiveEntry(newEntry, raw);
                            }
                            str.append("regenerated file name: ").append(name).append(" -> ").append(newName).append("\n");
                        }
                    }
                }
            }

            str.append("finished ").append(total).append(" zip file then wrote to ").append(output);
            return str.toString();
        }

        private static class RenamedZipArchiveEntry extends ZipArchiveEntry {

            private RenamedZipArchiveEntry(ZipArchiveEntry entry, String name) throws ZipException {
                super(entry);
                setName(name);
                if (getExtraField(UnicodePathExtraField.UPATH_ID) != null) {
                    removeExtraField(UnicodePathExtraField.UPATH_ID);
                }
            }
        }

        @Override
        public String run(Args args) throws Exception {
            var paths = Arrays.stream(args.readArg("path").val().split(","))
                .map(Path::of)
                .toList();
            var out = args.readArg("out").optVal().orElse("./merged.zip");

            return merge(paths, Path.of(out));
        }

        @Override
        public boolean shouldWriteOut(Args args) {
            return false;
        }
    }

    record LinkCovertTool() implements Tool.SimpleTool {

        private static final String DESKTOP_EXTENSION = ".desktop";
        private static final String WEBLOC_EXTENSION = ".webloc";

        @Override
        public String run(Tool.Args args) throws Exception {
            var input = Path.of(args.readArg("path").requiredVal("path must be specified"));
            if (!Files.exists(input)) {
                throw new FileNotFoundException("Link input does not exist: " + input);
            }
            if (!Files.isDirectory(input)) {
                return convert(input);
            }

            try (var files = Files.list(input)) {
                var converted = new ArrayList<String>();
                for (var file : files
                    .filter(Files::isRegularFile)
                    .filter(LinkCovertTool::isSupported)
                    .sorted()
                    .toList()) {
                    converted.add(convert(file));
                }
                return String.join("\n", converted);
            }
        }

        static String convert(Path file) throws IOException, SAXException,
            javax.xml.parsers.ParserConfigurationException {
            if (!Files.isRegularFile(file)) {
                throw new IllegalArgumentException("Link input is not a regular file: " + file);
            }

            var filename = file.getFileName().toString();
            var lowerName = filename.toLowerCase(Locale.ROOT);
            var title = filename.substring(0, filename.lastIndexOf('.'));
            var url = switch (extension(lowerName)) {
                case DESKTOP_EXTENSION -> readDesktop(file);
                case WEBLOC_EXTENSION -> readWebloc(file);
                default -> throw new IllegalArgumentException("Unsupported link file: " + file);
            };
            if (url.isBlank()) {
                throw new IllegalArgumentException("No URL found in link file: " + file);
            }
            if (url.indexOf('\n') >= 0 || url.indexOf('\r') >= 0 || url.indexOf('\0') >= 0) {
                throw new IllegalArgumentException("URL must not contain line breaks: " + file);
            }

            return "* [" + escapeMarkdownLabel(title) + "](" + escapeMarkdownUrl(url) + ")";
        }

        private static boolean isSupported(Path path) {
            var name = path.getFileName().toString().toLowerCase(Locale.ROOT);
            return name.endsWith(DESKTOP_EXTENSION) || name.endsWith(WEBLOC_EXTENSION);
        }

        private static String extension(String filename) {
            if (filename.endsWith(DESKTOP_EXTENSION)) {
                return DESKTOP_EXTENSION;
            }
            if (filename.endsWith(WEBLOC_EXTENSION)) {
                return WEBLOC_EXTENSION;
            }
            return "";
        }

        private static String readDesktop(Path file) throws IOException {
            var inDesktopEntry = false;
            String url = null;
            for (var line : Files.readAllLines(file, StandardCharsets.UTF_8)) {
                var value = line.trim();
                if (value.startsWith("[") && value.endsWith("]")) {
                    inDesktopEntry = value.equals("[Desktop Entry]");
                } else if (inDesktopEntry && !value.isEmpty() && !value.startsWith("#")) {
                    var separator = value.indexOf('=');
                    if (separator > 0 && value.substring(0, separator).equals("URL")) {
                        url = unescapeDesktopValue(value.substring(separator + 1));
                        break;
                    }
                }
            }
            return url == null ? "" : url.trim();
        }

        private static String unescapeDesktopValue(String value) {
            var result = new StringBuilder(value.length());
            for (int i = 0; i < value.length(); i++) {
                char current = value.charAt(i);
                if (current == '\\' && i + 1 < value.length()) {
                    char escaped = value.charAt(++i);
                    result.append(switch (escaped) {
                        case 's' -> ' ';
                        case 'n' -> '\n';
                        case 't' -> '\t';
                        case 'r' -> '\r';
                        case '\\' -> '\\';
                        default -> escaped;
                    });
                } else {
                    result.append(current);
                }
            }
            return result.toString();
        }

        private static String readWebloc(Path file) throws IOException, SAXException,
            javax.xml.parsers.ParserConfigurationException {
            var factory = DocumentBuilderFactory.newInstance();
            factory.setFeature(XMLConstants.FEATURE_SECURE_PROCESSING, true);
            factory.setFeature("http://xml.org/sax/features/external-general-entities", false);
            factory.setFeature("http://xml.org/sax/features/external-parameter-entities", false);
            factory.setFeature("http://apache.org/xml/features/nonvalidating/load-external-dtd", false);
            factory.setXIncludeAware(false);
            factory.setExpandEntityReferences(false);
            factory.setAttribute(XMLConstants.ACCESS_EXTERNAL_DTD, "");
            factory.setAttribute(XMLConstants.ACCESS_EXTERNAL_SCHEMA, "");

            var builder = factory.newDocumentBuilder();
            builder.setErrorHandler(new org.xml.sax.helpers.DefaultHandler() {
                @Override
                public void error(org.xml.sax.SAXParseException e) throws SAXException {
                    throw e;
                }

            });
            var document = builder.parse(file.toFile());
            var keys = document.getElementsByTagName("key");
            for (int i = 0; i < keys.getLength(); i++) {
                var key = keys.item(i);
                if (!"URL".equals(key.getTextContent().trim())) {
                    continue;
                }
                Node value = key.getNextSibling();
                while (value != null && value.getNodeType() != Node.ELEMENT_NODE) {
                    value = value.getNextSibling();
                }
                if (value instanceof Element element && element.getTagName().equals("string")) {
                    return element.getTextContent().trim();
                }
            }
            return "";
        }

        private static String escapeMarkdownLabel(String value) {
            return value.replace("\\", "\\\\")
                .replace("[", "\\[")
                .replace("]", "\\]");
        }

        private static String escapeMarkdownUrl(String value) {
            return value.trim()
                .replace(" ", "%20")
                .replace("\\", "\\\\")
                .replace("(", "\\(")
                .replace(")", "\\)");
        }
    }

    record GetRecycleFilePath() implements SimpleTool {

        private List<String> getOriginalPaths(Path recycleBin) throws IOException {
            var paths = new LinkedHashSet<String>();

            try (Stream<Path> files = Files.walk(recycleBin)) {
                for (Path file : files.filter(Files::isRegularFile).sorted().toList()) {
                    var filename = file.getFileName().toString();
                    if (filename.startsWith("$I")) {
                        var originalPath = parseWindowsMetadata(file);
                        if (originalPath != null) {
                            paths.add(originalPath);
                        }
                    } else if (filename.endsWith(".trashinfo")) {
                        var originalPath = parseLinuxMetadata(file);
                        if (originalPath != null) {
                            paths.add(originalPath);
                        }
                    }
                }
            }

            return List.copyOf(paths);
        }

        private String parseWindowsMetadata(Path file) throws IOException {
            byte[] header;
            try (var input = Files.newInputStream(file)) {
                header = input.readNBytes(28);
            }
            if (header.length < 28) {
                return null;
            }

            ByteBuffer buffer = ByteBuffer.wrap(header).order(ByteOrder.LITTLE_ENDIAN);

            long version = buffer.getLong(0);
            if (version != 1 && version != 2) {
                return null;
            }

            long pathLength = Integer.toUnsignedLong(buffer.getInt(24));
            long pathBytes = pathLength * Character.BYTES;
            if (pathLength == 0 || pathBytes > 1024 * 1024) {
                return null;
            }

            byte[] pathData;
            try (var input = Files.newInputStream(file)) {
                input.skipNBytes(28);
                pathData = input.readNBytes((int) pathBytes);
            }
            if (pathData.length != pathBytes) {
                return null;
            }
            return StandardCharsets.UTF_16LE.decode(ByteBuffer.wrap(pathData))
                .toString()
                .replace("\0", "");
        }

        private String parseLinuxMetadata(Path infoFile) throws IOException {
            var section = false;
            String encodedPath = null;
            for (String line : Files.readAllLines(infoFile, StandardCharsets.UTF_8)) {
                var value = line.trim();
                if (value.startsWith("[") && value.endsWith("]")) {
                    section = value.equals("[Trash Info]");
                } else if (section && value.startsWith("Path=")) {
                    encodedPath = value.substring("Path=".length());
                    break;
                }
            }
            if (encodedPath == null || encodedPath.isBlank()) {
                return null;
            }

            var infoDirectory = infoFile.getParent();
            if (infoDirectory == null || infoDirectory.getParent() == null) {
                return null;
            }
            var trashedFile = infoDirectory.getParent()
                .resolve("files")
                .resolve(infoFile.getFileName().toString().substring(
                    0, infoFile.getFileName().toString().length() - ".trashinfo".length()));
            if (!Files.exists(trashedFile)) {
                return null;
            }

            return URLDecoder.decode(encodedPath.replace("+", "%2B"), StandardCharsets.UTF_8);
        }

        @Override
        public String run(Args args) throws Exception {
            Path recycleBin = Paths.get(args.readArg("path").val());
            return String.join("\n", getOriginalPaths(recycleBin));
        }
    }

    @Override
    public Args config() {
        return new Args()
            .arg(new Arg("util", null, "util name, support: " + utilMap.keySet(), true, "count"))
            .arg(new Arg("path", null, "input file path", false, "./demo.csv", FileType.file))
            .arg(new Arg("out", null, "output file path, if none will use stdout", false, "./output.csv", FileType.file))
            .arg(new Arg("samplePath", null, "sample file path, when using count, this parameter should be set", false, "./sample.csv"))
            .arg(new Arg("threadSize", "1", "count thread size, when using count, this parameter can be set", false, null))
            .arg(new Arg("splitIdx", null, "split by index, when using split, this parameter can be set", false, "2"))
            .arg(new Arg("splitChar", null, "split by character, when using split, this parameter can be set", false, "foo"))
            .arg(new Arg("splitDirection", "forward", "split direction, when using split, this parameter can be set, forward or back", false, "forward"))
            .arg(new Arg("dupMinSize", "1", "file min size", false, null))
            .arg(new Arg("dupOutjson", "false", "json output", false, null))
            .arg(new Arg("dupOnlySameName", "false", "only compare filename", false, null))
            .arg(new Arg("dupIgnore", String.join(",", ".git", "__pycache__", ".DS_Store"), "ignore files", false, null))
            .arg(new Arg("foreachDo", null, "command to run for each matching file or folder: file, filenoext, order, ext", false, "zip $file.zip $file"))
            .arg(new Arg("filter", ".*", "regular expression matched against each target name", false, ".*\\.txt"))
            .arg(new Arg("folder", "false", "apply to folders instead of files", false, "true"))
            .arg(new Arg("clippingsToMdType", ClippingsToMd.ClipType.kindle.name(), "support: " + Arrays.toString(ClippingsToMd.ClipType.values()), false, null))
            .arg(new Arg("dry-run", "true", "print commands without executing them", false, "false"))
            .runnerTypes(Set.of(RunnerType.CLI, RunnerType.GUI));
    }
}
