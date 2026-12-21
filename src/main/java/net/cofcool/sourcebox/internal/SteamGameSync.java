package net.cofcool.sourcebox.internal;

import com.fasterxml.jackson.annotation.JsonProperty;
import com.fasterxml.jackson.core.JsonProcessingException;
import com.fasterxml.jackson.databind.json.JsonMapper;
import net.cofcool.sourcebox.ToolName;
import net.cofcool.sourcebox.internal.api.entity.ActionRecord;
import net.cofcool.sourcebox.internal.api.entity.ActionState;
import net.cofcool.sourcebox.internal.api.entity.ActionType;
import net.cofcool.sourcebox.internal.api.entity.ListData;
import net.cofcool.sourcebox.util.JsonUtil;
import net.cofcool.sourcebox.util.Utils;

import java.io.File;
import java.io.IOException;
import java.net.http.HttpRequest;
import java.time.LocalDateTime;
import java.util.List;

public class SteamGameSync extends BaseRecord {
    @Override
    public ToolName name() {
        return ToolName.syncGame;
    }

    @Override
    protected ActionType.Type currentType() {
        return ActionType.Type.game;
    }

    @Override
    protected boolean callOthers(Args args) throws Exception {
        if (args.readArg("importGames").isPresent()) {
            importGames(args);
            return true;
        }
        return false;
    }

    @Override
    public Args config() {
        return super.config()
            .arg(new Arg("importGames", null, "api type", false, "steam"))
            .arg(new Arg("steamApiKey", null, "steam api key", false, "3224erwerew"))
            .arg(new Arg("steamId", null, "steam user id", false, "213123"));
    }

    private void importGames(Args args) throws IOException {
        var games = getOwnedSteamGames(
            args.readArg("steamApiKey").requiredVal("steamApiKey must be provided"),
            args.readArg("steamId").requiredVal("steamId must be provided")
        );
        if (games == null) {
            throw new IllegalStateException("read game lib error");
        }
        games.response().games().stream().map(this::convertToActionRecord).forEach(this::updateState);
        args.getContext().write("sync " + games.response().gameCount() + " game");
    }

    private ActionRecord convertToActionRecord(SteamGame game) {
        return ActionRecord.builder()
            .id(Utils.md5(game.appid() + ""))
            .name(game.name())
            .icon(game.imgIconUrl())
            .state(ActionState.todo.name())
            .category("Steam")
            .type(ActionType.Type.game.name())
            .remark("appid: " + game.appid())
            .start(LocalDateTime.now())
            .duration(Math.toIntExact(game.playtimeForever()*60))
            .build();
    }

    public record SteamGame(
        long appid,
        String name,
        @JsonProperty("playtime_forever")
        long playtimeForever,
        @JsonProperty("img_icon_url")
        String imgIconUrl
    ) {
    }

    record SteamResponse(@JsonProperty("game_count") Integer gameCount, List<SteamGame> games){}

    record SteamResult(SteamResponse response){}

    private SteamResult getOwnedSteamGames(String apiKey, String steamId) {
        String url = "https://api.steampowered.com/"
            + "IPlayerService/GetOwnedGames/v1/"
            + "?key=" + apiKey
            + "&steamid=" + steamId
            + "&include_appinfo=true";

        return Utils.requestAPI(url, "", SteamResult.class, HttpRequest.Builder::GET, e -> {
            if (e != null) {
                getLogger().error("read steam game error", e);
            }
        });
    }

}