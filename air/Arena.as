package {
    import flash.desktop.NativeApplication;
    import flash.desktop.Clipboard;
    import flash.desktop.ClipboardFormats;
    import flash.display.*;
    import flash.events.*;
    import flash.media.*;
    import flash.net.URLRequest;
    import flash.utils.*;

    [SWF(width="800",height="600",backgroundColor="#000000",frameRate="60")]
    public final class Arena extends Sprite {
        private var game:Loader, ui:RoomUI, match:OriginalMatch, bridge:NetBridge;
        private var host:Stage, lastWatch:int;
        private var inMenu:Boolean,linked:Boolean,leaving:Boolean,attempt:Boolean,helperFailed:Boolean;
        private var connectAt:int,backAt:int,nextBind:int;
        private var f2:Boolean=false,scene:String="";

        public function Arena(pluginStage:Stage=null){
            host=pluginStage||stage;
            if(!pluginStage){
                host.scaleMode=StageScaleMode.SHOW_ALL;host.align="";
                game=new Loader();
                addChild(game);
                game.contentLoaderInfo.addEventListener(IOErrorEvent.IO_ERROR,function(e:IOErrorEvent):void{
                    fail("未找到原版游戏，请检查游戏目录。");
                });
            }
            match=new OriginalMatch(game,send,fromMatch,open);
            ui=new RoomUI(host,match,command);
            host.addEventListener(KeyboardEvent.KEY_DOWN,onKey,false,200000);
            host.addEventListener(KeyboardEvent.KEY_DOWN,onKey,true,200000);
            host.addEventListener(KeyboardEvent.KEY_UP,onUp,false,200000);
            host.addEventListener(KeyboardEvent.KEY_UP,onUp,true,200000);
            NativeApplication.nativeApplication.addEventListener(Event.EXITING,close);
            bridge=new NetBridge(fromNet,!game);
            if(game)game.load(new URLRequest("launch.swf"));
            host.addEventListener(Event.ENTER_FRAME,update);
        }
        private function close(e:Event=null):void{if(bridge)bridge.close()}
        private function update(e:Event):void{
            var now:int=getTimer();
            if(now-lastWatch<100)return;
            lastWatch=now;
            watch();
        }
        private function open():void{
            if(inMenu)return;
            inMenu=true;
            if(helperFailed){bridge=new NetBridge(fromNet,!game);helperFailed=false}
            if(!bridge.available)bridge.start();
            ui.networkMenu();
        }
        private function onKey(e:KeyboardEvent):void{
            if(e.keyCode==122&&(game||inMenu)){
                e.stopImmediatePropagation();
                try{host.displayState=host.displayState==StageDisplayState.NORMAL?StageDisplayState.FULL_SCREEN_INTERACTIVE:StageDisplayState.NORMAL}catch(err:Error){}
                return;
            }
            if(!inMenu)return;
            if(nextBind){e.stopImmediatePropagation();return}
            if(match.active&&match.started&&e.keyCode==113){
                e.stopImmediatePropagation();
                if(f2)return;
                f2=true;
                if(backAt&&getTimer()-backAt<3000){backAt=0;back(true)}
                else{backAt=getTimer();ui.banner("再按一次 F2，双方回到对战房间",3000)}
                return;
            }
            if(ui.key(e))e.stopImmediatePropagation();
        }
        private function onUp(e:KeyboardEvent):void{if(e.keyCode==113)f2=false;ui.routes.released(e.keyCode)}
        private function watch():void{
            try{
                if(!match.ready){match.boot();return}
                if(!inMenu)return;
                var now:int=getTimer(),st:String=match.scene;
                if(st!=scene){
                    scene=st;
                }
                if(connectAt&&now-connectAt>34000){fail("连接超时，请重新建房。");return}
                if(nextBind!=0){
                    if(nextBind>0&&now>=nextBind)rejoin();
                    return;
                }
                if(ui.screen=="menu"){
                    if(st=="LANGameState")ui.attachMenu();
                    if(st=="MenuStage"){inMenu=false;ui.title()}
                }
                if(!match.active)return;
                if(st=="SelectFighterStage"||st=="LoadingStage"||st=="GameStage"){
                    if(ui.screen=="room"){ui.dropToast();ui.releaseRoom()}
                    ui.screen=st=="GameStage"?"fight":st=="SelectFighterStage"?"select":"load";
                    if(st=="LoadingStage")match.loading();
                }
                if(match.started&&(st=="LANGameState"||st=="MenuStage"||st=="LANRoomState"&&ui.screen!="room")){
                    back(true);
                }
            }catch(e:Error){fail("原版接口错误 #"+e.errorID)}
        }
        private function command(action:String):void{
            if(action=="exit"){close();NativeApplication.nativeApplication.exit();return}
            if(leaving)return;
            try{
                switch(action){
                case "configure":
                    if(attempt||!inMenu)return;
                    if(!bridge.available){ui.banner("联机程序暂未启动，请检查 BVN-Online 文件夹");return}
                    // A paste is an explicit user action. Never poll the
                    // clipboard or pass unrelated clipboard data to the helper.
                    var raw:String=Clipboard.generalClipboard.getData(ClipboardFormats.TEXT_FORMAT) as String;
                    if(raw)raw=raw.replace(/^[\s\uFEFF]+|[\s\uFEFF]+$/g,"");
                    if(!raw||raw.indexOf("BVN1|")!=0||raw.length>3000||/[^\x21-\x7e]/.test(raw)){
                        ui.banner("请先复制服主发来的整行 BVN1 连接码，再按 V。",4200);return;
                    }
                    send({t:"configure",text:raw});return;
                case "probe":
                    if(attempt||!inMenu||!bridge.available){ui.routes.probeFailed();return}
                    send({t:"probe",seq:ui.routes.request});return;
                case "cancelProbe":
                    if(bridge.available)send({t:"cancelProbe"});return;
                case "create":case "join":
                    if(attempt||!inMenu)return;
                    if(!bridge.available){ui.banner("联机组件未就绪，请稍后重试");return}
                    if(!ui.routes.configured){ui.banner("请先按 V 导入服务器连接码。");return}
                    attempt=true;connectAt=getTimer();ui.wait(action=="create");
                    send({t:action,p2p:ui.routes.p2p,code:action=="create"?"":ui.code});return;
                case "start":
                    if(match.canStart){match.start();ui.dropToast()}return;
                case "leave":leave("");return;
                case "title":
                    if(attempt)leave("");
                    inMenu=false;ui.title();match.showMenu();return;
                }
            }catch(e:Error){fail("操作未完成 #"+e.errorID)}
        }
        private function send(data:Object):void{
            bridge.write(data);
        }
        private function fromNet(m:Object):void{
            try{
                if(m.t=="left"){leaving=false;return}
                if(m.t=="hello")return;
                if(m.t=="profile"){
                    ui.routes.profile(m.code?String(m.code):"");
                    if(m.text&&inMenu)ui.banner(String(m.text),4300);
                    return;
                }
                if(m.t=="probe"){ui.routes.result(m);return}
                if(m.t=="error"){
                    // A connection error can be queued just before the user
                    // presses Esc. A live helper still acknowledges the leave.
                    if(leaving&&bridge.available)return;
                    leaving=false;helperFailed=!bridge.available;
                    if(helperFailed)ui.routes.profile("");
                    if(attempt)leave(String(m.text),false);
                    else if(inMenu)ui.banner(String(m.text),5200);
                    return;
                }
                if(leaving||!attempt)return;
                switch(m.t){
                case "pair":case "tick":case "drain":match.confirm(m);break;
                case "room":
                    ui.code=m.code;
                    if(ui.lead&&!match.active){
                        connectAt=0;match.openRoom(true,ui.code);
                    }
                    break;
                case "negotiating":
                    connectAt=getTimer();ui.routes.route=String(m.route);ui.ping();break;
                case "online":
                    ui.routes.route=String(m.route);
                    linked=true;ui.online=true;ui.ping();connectAt=getTimer();
                    if(!ui.lead)match.openRoom(false,ui.code);
                    match.connected();
                    break;
                case "stats":
                    ui.routes.route=String(m.route);ui.routes.variation=int(m.variation);
                    ui.rtt=int(m.ms);match.ping=ui.rtt;match.linkName=ui.routes.nameOfRoute;ui.ping();break;
                case "dial":match.dial(int(m.tcp),int(m.udp));break;
                case "detached":
                    if(nextBind<0)nextBind=getTimer()+480;
                    break;
                case "phase":
                    if(m.step=="return"){back(false);break}
                    match.peer(m);break;
                }
            }catch(e:Error){fail("房间连接异常 #"+e.errorID)}
        }
        private function fromMatch(kind:String,text:String):void{
            switch(kind){
            case "room":ui.enterRoom();connectAt=0;break;
            case "guest":connectAt=0;ui.ping();break;
            case "error":fail(text);break;
            }
        }
        private function back(local:Boolean):void{
            if(!attempt||!linked||!match.active||nextBind)return;
            if(local)send({t:"phase",step:"return"});
            nextBind=-1;
            connectAt=getTimer();
            backAt=0;ui.releaseRoom();ui.dropToast();ui.screen="return";
            match.dispose();match.enterNetwork();
            send({t:"phase",step:"back"});
            ui.banner("正在返回房间…",15000);
        }
        private function rejoin():void{
            nextBind=0;connectAt=getTimer();
            match.openRoom(ui.lead,ui.code);match.connected();
        }
        private function leave(reason:String,notify:Boolean=true):void{
            if(notify&&bridge.available&&attempt){
                leaving=true;send({t:"leave"});
            }
            attempt=false;linked=false;connectAt=0;nextBind=0;backAt=0;
            ui.releaseRoom();ui.closeDialog();ui.dropToast();match.dispose();
            if(inMenu){
                try{ui.networkMenu()}
                catch(e:Error){
                    // Controller cleanup can be asynchronous when the peer
                    // closes while the native LANRoomState is being built.
                    setTimeout(recoverMenu,600);
                }
            }
            if(reason)ui.banner(reason,5500);
        }
        private function recoverMenu():void{
            if(attempt||!inMenu)return;
            try{ui.networkMenu()}catch(err:Error){
                inMenu=false;ui.title();match.showMenu();
            }
        }
        private function fail(reason:String):void{
            if(attempt)leave(reason);else ui.banner(reason,4800);
        }
    }
}
