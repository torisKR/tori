import test from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import {assembleDocument, assembleShellDocument, WIDGET_THEME_VARS} from "../shared/components/generative-ui/assemble-document.ts";
import {renderRelayCallbackPage} from "../electron/mobile-relay-oauth.ts";

const root = new URL("../", import.meta.url);
const read = path => fs.readFileSync(new URL(path, root), "utf8");
const records = JSON.parse(read("shared/themes/base46/themes.json"));
const marker = "<p>synthetic-widget</p>";
const css = doc => doc.match(/<style>([\s\S]*?)<\/style>/)[1];
const vars = block => Object.fromEntries([...block.matchAll(/\s(--[a-z0-9-]+):\s*([^;]+);/g)].map(m => [m[1],m[2]]));
const stockBlocks = doc => {
    const match = css(doc).match(/:root\s*\{([^}]+)\}\s*\[data-theme="dark"\], html.dark\s*\{([^}]+)\}/);
    assert.ok(match, "stock light and dark rules exist");
    return [vars(match[1]), vars(match[2])];
};
function expectedStock(row, dark) {
    const b = row.base_30;
    const bg = dark ? b.one_bg : b.black;
    const card = dark ? b.black2 : b.black;
    const secondary = dark ? b.one_bg2 : b.darker_black;
    return {
        "--background": bg, "--foreground": b.white, "--card": card, "--card-foreground": b.white,
        "--popover": card, "--popover-foreground": b.white, "--primary": b.blue, "--primary-foreground": b.black,
        "--secondary": secondary, "--secondary-foreground": b.white,
        "--muted": dark ? b.one_bg3 : b.darker_black, "--muted-foreground": b.grey_fg2,
        "--accent": dark ? b.green : b.black2, "--accent-foreground": dark ? b.black : b.white,
        "--destructive": b.red, "--destructive-foreground": b.black,
        "--border": b.grey_fg2, "--input": secondary, "--ring": b.blue,
        "--chart-1": b.blue, "--chart-2": b.purple, "--chart-3": b.yellow, "--chart-4": b.green, "--chart-5": b.red,
    };
}
function luminance(h) {
    const values = [1,3,5].map(i => parseInt(h.slice(i,i+2),16)/255).map(v=>v<=.04045?v/12.92:((v+.055)/1.055)**2.4);
    return values.reduce((sum,v,i)=>sum+v*[.2126,.7152,.0722][i],0);
}
function ratio(a,b) {
    const [l,h] = [luminance(a),luminance(b)].sort((a,b)=>a-b);
    return (h+.05)/(l+.05);
}
function blend(a,b,f) {
    return "#" + [1,3,5].map(i=>Math.round(parseInt(a.slice(i,i+2),16)*(1-f)+parseInt(b.slice(i,i+2),16)*f).toString(16).padStart(2,"0")).join("").toUpperCase();
}
const rampRoles = {purple:"purple", teal:"teal", coral:"orange", pink:"baby_pink", gray:"grey_fg2", blue:"blue", green:"green", amber:"yellow", red:"red"};
const light = records["tori-daybreak"];
const dark = records["tori-harbor"];
function expectedRamp(role) {
    const l = light.base_30[role], d = dark.base_30[role];
    return [blend(light.base_30.black,l,.07),blend(d,dark.base_30.white,.35),d,l,blend(dark.base_30.one_bg,d,.10)];
}

test("stock CSS uses only original Tori roles, with contrast", () => {
    for (const isDark of [false,true]) {
        const docs = [assembleDocument(marker,isDark),assembleShellDocument(isDark)];
        for (const doc of docs) {
            assert.ok(!css(doc).includes("#282c34"),"historical inherited stock value present");
            assert.ok(css(doc).includes("html { background: var(--background);"),"stock background is visible");
            const blocks = stockBlocks(doc);
            for (const [i,row] of [light,dark].entries()) {
                const expected = expectedStock(row,Boolean(i));
                for (const key of WIDGET_THEME_VARS) assert.equal(blocks[i][key],expected[key],key);
                const b = blocks[i];
                for (const [f,bg] of [["--foreground","--background"],["--card-foreground","--card"],["--popover-foreground","--popover"],["--primary-foreground","--primary"],["--secondary-foreground","--secondary"],["--muted-foreground","--muted"],["--accent-foreground","--accent"],["--destructive-foreground","--destructive"]])
                    assert.ok(ratio(b[f],b[bg])>=4.5,`${f}/${bg}`);
                for (const c of ["--chart-1","--chart-2","--chart-3","--chart-4","--chart-5"]) assert.ok(ratio(b[c],b["--background"])>=4.5,c);
                assert.ok(ratio(b["--ring"],b["--background"])>=3,"focus ring contrast");
            }
        }
    }
});

test("held legacy snapshot ignores chrome and its color overrides, without mutating saved flags", () => {
    for (const isDark of [false,true]) {
        for (const retroTheme of ["win98","winxp","longhorn","longhorn-dark","unknown-retro"]) {
            const theme = Object.freeze({isDark,retroTheme,cssVars:Object.freeze({"--background":"#123456"})});
            assert.ok(assembleDocument(marker,theme)===assembleDocument(marker,isDark),`held ${retroTheme} document differs`);
            assert.ok(assembleShellDocument(theme)===assembleShellDocument(isDark),`held ${retroTheme} shell differs`);
            assert.equal(theme.retroTheme,retroTheme);
        }
        const theme = Object.freeze({isDark,win98:true,cssVars:Object.freeze({"--background":"#123456"})});
        assert.ok(assembleDocument(marker,theme)===assembleDocument(marker,isDark),"legacy win98 flag differs");
        assert.equal(theme.win98,true);
    }
    const source=read("shared/components/generative-ui/assemble-document.ts");
    for (const token of ["WIN98_WIDGET_CSS","WINXP_WIDGET_CSS","LONGHORN_WIDGET_CSS","LONGHORN_DARK_WIDGET_CSS","data:image/svg+xml","clip-rule='evenodd'"]) assert.ok(!source.includes(token),`held source ${token}`);
});

test("modern custom computed colors are scoped to an allowlist and cannot add CSS or markup", () => {
    const snapshot = Object.freeze({isDark: true,cssVars:Object.freeze({
       "--background":" #223344 ","--foreground":"rgb(11 22 33 / 80%)","--primary":"oklch(70% .12 160)",
       "--chart-1":"rebeccapurple","--chart-2":"color(display-p3 0.3 0.4 0.5)",
       "--card":"#123456; } body { --injected-card: 1; }","--border":"</style><script>INJECTED</script>",
       "--ring":"url(https://invalid.example/synthetic)","--unknown":"#ff1234","--input":"var(--untrusted)"
    })});
    const doc=assembleDocument(marker,snapshot);
    for (const value of ["--background: #223344;","--foreground: rgb(11 22 33 / 80%);","--primary: oklch(70% .12 160);","--chart-1: rebeccapurple;","--chart-2: color(display-p3 0.3 0.4 0.5);"]) assert.ok(css(doc).includes(value),value);
    for (const value of ["--injected-card","INJECTED","invalid.example/synthetic","--unknown:","#ff1234","var(--untrusted)"]) assert.ok(!doc.includes(value),value);
    assert.equal(snapshot.cssVars["--background"]," #223344 ");
});

test("nine original ramps preserve named classes and readable label roles", () => {
    const stock=css(assembleDocument(marker,false));
    for (const [name,role] of Object.entries(rampRoles)) {
        const [s50,s100,s200,s600,s800]=expectedRamp(role);
        const expectedLight=`svg .c-${name} { --ramp-fill: ${s50}; --ramp-stroke: ${s600}; --ramp-title: ${s800}; --ramp-sub: ${s600}; }`;
        const expectedDark=`html.dark svg .c-${name} { --ramp-fill: ${s800}; --ramp-stroke: ${s200}; --ramp-title: ${s100}; --ramp-sub: ${s200}; }`;
        // The same dark stop is the light-mode title and dark-mode fill;
        // check all required label/fill pairs.
        assert.ok(stock.includes(expectedLight),name+" light ramp");
        assert.ok(stock.includes(expectedDark),name+" dark ramp");
        for (const [f,bg] of [[s600,s50],[s800,s50],[s100,s800],[s200,s800]]) assert.ok(ratio(f,bg)>=4.5,`${name} ${f}/${bg}`);
    }
});

test("generated Go HTTP and native stock CSS/ramp source stay in parity", () => {
    const table=JSON.parse(read("server-go/internal/genui/template.json"));
    for (const [name,isDark] of [["light",false],["dark",true]]) assert.ok(table[name].prefix+marker+table[name].suffix===assembleDocument(marker,isDark),name+" Go template drift");
    const native=read("desktop-native/internal/app/bp_genui_doc_gen.go");
    const nativeTheme=native.match(/var bpgThemeCSS = `([\s\S]*?)`/)[1];
    const tsTheme=css(assembleDocument(marker,false)).split("\n* { box-sizing:")[0];
    assert.ok(nativeTheme.trim()===tsTheme.trim(),"native/TS stock CSS drift");
    for (const [name,role] of Object.entries(rampRoles)) {
        const values=expectedRamp(role);
        const needle=`{"${name}", [5]string{${values.map(v=>JSON.stringify(v)).join(", ")}}}`;
        assert.ok(native.includes(needle),name+" native ramp drift");
    }
});

test("OAuth result pages use original local colors; relay page does not request former logo/font assets", () => {
    const relay=renderRelayCallbackPage({ok:true,title:"<synthetic>",message:"&message",communityUrl:"https://invalid.example/legacy"});
    assert.ok(relay.includes("&lt;synthetic&gt;")&&relay.includes("&amp;message"),"escaping");
    assert.ok(relay.includes("You can close this tab."),"existing success hint");
    assert.ok(!relay.includes("invalid.example/legacy"),"former logo/font request retained");
    assert.ok(!relay.includes("@font-face"),"former font request retained");
    for (const b of [light.base_30,dark.base_30]) for (const key of ["black","white","grey_fg2"]) assert.ok(relay.includes(b[key]),key+" relay original");
    const server=read("electron/server.ts").split("private renderOAuthCallbackPage(")[1].split("private async getMCPOAuthStatus(")[0];
    for (const token of ["#282c34","#e06c75","#7299a0","#5ba692","rgba(91, 166, 146"]) assert.ok(!server.includes(token),"old OAuth color "+token);
    assert.ok(server.includes('base46Themes["tori-daybreak"]')&&server.includes('base46Themes["tori-harbor"]'),"OAuth page references original themes");
});
