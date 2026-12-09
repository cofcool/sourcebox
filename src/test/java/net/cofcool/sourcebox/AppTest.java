package net.cofcool.sourcebox;

import java.io.File;
import java.io.ByteArrayOutputStream;
import java.io.PrintStream;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import net.cofcool.sourcebox.Tool.RunnerType;
import net.cofcool.sourcebox.logging.Logger;
import net.cofcool.sourcebox.logging.LoggerFactory;
import org.junit.jupiter.api.Assertions;
import org.junit.jupiter.api.BeforeAll;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.io.TempDir;

class AppTest {

    @TempDir
    static File file;

    @BeforeAll
    static void init() {
        App.GLOBAL_CFG_DIR = file.getAbsolutePath();
    }

    @Test
    void runWithNoName() throws Exception {
        App.main(new String[]{"--tool=test"});
    }

    @Test
    void run() throws Exception {
        App.main(new String[]{"--tool=" + ToolName.converts.name(),  "--cmd=now"});
    }

    @Test
    void runWithCfg() throws Exception {
        File cfg = new File(file, "mytool.cfg");
        App.main(new String[]{"--cfg=" + cfg.getAbsolutePath()});
        Assertions.assertTrue(new File(App.globalCfgDir("mytool.cfg")).exists());
    }

    @Test
    void runWithDefaultCfg() throws Exception {
        File cfg = new File(file, "mytool.cfg");
        App.main(new String[]{"--defaultConfig="});
        Assertions.assertTrue(new File(App.globalCfgDir("mytool.cfg")).exists());
    }

    @Test
    void runWithHelp() throws Exception {
        App.main(new String[]{"--tool=" + ToolName.converts.name()});
    }

    @Test
    void runWithCompletion() throws Exception {
        App.main(new String[]{"--completion=zsh", "--completionOut=" + file.getAbsolutePath()});
        Assertions.assertTrue(new File(file, "_sourcebox").exists());
    }

    @Test
    void completionUsesFileTypesForPathSuggestions() throws Exception {
        var bashFile = new File(file, "sourcebox-bash-completion");
        var zshFile = new File(file, "sourcebox-zsh-completion");
        App.generateCompletion("bash", bashFile.getAbsolutePath(), "sourcebox");
        App.generateCompletion("zsh", zshFile.getAbsolutePath(), "sourcebox");

        var bash = Files.readString(bashFile.toPath());
        var zsh = Files.readString(zshFile.toPath());
        Assertions.assertTrue(bash.contains("htmlDown:--urlFile) pathType=\"file\";;"));
        Assertions.assertTrue(bash.contains("htmlDown:--folder) pathType=\"folder\";;"));
        Assertions.assertTrue(bash.contains("compgen -f -- \"$pathCur\""));
        Assertions.assertTrue(bash.contains("compgen -d -- \"$pathCur\""));
        Assertions.assertTrue(zsh.contains("--urlFile=[link file path]:file:_files"));
        Assertions.assertTrue(zsh.contains("--folder=[html file folder path]:directory:_files -/"));
    }

    @Test
    void jsonArgsReadsToolDefaultsFromGlobalConfig() throws Exception {
        Files.writeString(new File(file, "mytool.cfg").toPath(), "converts.cmd=md5\n");
        var originalOut = System.out;
        var output = new ByteArrayOutputStream();
        try (var capturedOut = new PrintStream(output, true, StandardCharsets.UTF_8)) {
            System.setOut(capturedOut);
            App.main(new String[]{"--jsonArgs=" + ToolName.converts.name()});
        } finally {
            System.setOut(originalOut);
        }
        var json = output.toString(StandardCharsets.UTF_8);
        Assertions.assertTrue(json.contains("\"key\":\"cmd\""));
        Assertions.assertTrue(json.contains("\"val\":\"md5\""));
    }

    @Test
    void runWithCompletionDefaultDir() throws Exception {
        var oldHome = System.getProperty("user.home");
        var tempHome = new File(file, "home");
        System.setProperty("user.home", tempHome.getAbsolutePath());
        try {
            App.generateCompletion("bash", null, "sb");
            App.generateCompletion("zsh", null, "sb");
            Assertions.assertTrue(new File(tempHome, ".local/share/bash-completion/completions/sourcebox").exists());
            Assertions.assertTrue(new File(tempHome, ".zsh/completions/_sourcebox").exists());
        } finally {
            if (oldHome == null) {
                System.clearProperty("user.home");
            } else {
                System.setProperty("user.home", oldHome);
            }
        }
    }

    @Test
    void runWithArchive() throws Exception {
        App.main(new String[]{"--archive=true"});
        var file1 = new File(App.ZIP_FILE);
        Assertions.assertTrue(file1.exists());
        file1.delete();
    }

    @Test
    void runWithHelp1() throws Exception {
        App.main(new String[]{"--help=" + ToolName.converts.name()});
    }

    @Test
    void printAllHelp() {
        for (Tool tool : App.supportTools(RunnerType.CLI)) {
            System.out.println(tool.name());
            System.out.println(tool.config().toHelpString());
            System.out.println("-------");
        }
    }

    @Test
    void logAllHelp() {
        Logger log = LoggerFactory.getLogger(this.getClass());
        for (Tool tool : App.supportTools(RunnerType.CLI)) {
            log.info(tool.config().toHelpString());
        }
    }

    @Test
    void logGUIConfig() throws Exception {
        App.main(new String[]{"--mode=" + RunnerType.GUI});
    }


}