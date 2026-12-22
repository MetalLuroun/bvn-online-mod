package {
    import flash.desktop.NativeApplication;
    import flash.display.*;
    import flash.events.*;
    import flash.media.*;
    import flash.net.URLRequest;
    import flash.utils.*;

    [SWF(width="800",height="600",backgroundColor="#000000",frameRate="60")]
    public final class Arena extends Sprite {
        private var game:Loader=new Loader(), ui:RoomUI, match:OriginalMatch, bridge:NetBridge;
        private var inMenu:Boolean,linked:Boolean,leaving:Boolean,attempt:Boolean,helperFailed:Boolean;
        private var connectAt:int,backAt:int,nextBind:int;
        private var f2:Boolean=false,scene:String="";

        public function Arena(){
            stage.scaleMode=StageScaleMode.SHOW_ALL;stage.align="";
            addChild(game);
            match=new OriginalMatch(game,send,fromMatch,open);
            ui=new RoomUI(stage,match,command);
            game.uncaughtErrorEvents.addEventListener(UncaughtErrorEvent.UNCAUGHT_ERROR,runtimeError);
            game.contentLoaderInfo.addEventListener(IOErrorEvent.IO_ERROR,function(e:IOErrorEvent):void{
                fail("未找到原版游戏，请重新解压完整客户端。");
            });
            stage.addEventListener(KeyboardEvent.KEY_DOWN,onKey,false,200000);
            stage.addEventListener(KeyboardEvent.KEY_DOWN,onKey,true,200000);
            stage.addEventListener(KeyboardEvent.KEY_UP,onUp,false,200000);
            stage.addEventListener(KeyboardEvent.KEY_UP,onUp,true,200000);
            NativeApplication.nativeApplication.addEventListener(Event.EXITING,close);
            bridge=new NetBridge(fromNet);
            game.load(new URLRequest("launch.swf"));
            setInterval(watch,100);
        }
        private function close(e:Event=null):void{if(bridge)bridge.close()}
        private function runtimeError(e:UncaughtErrorEvent):void{
        }
        private function open():void{
            if(inMenu)return;
            inMenu=true;
            if(helperFailed){bridge=new NetBridge(fromNet);helperFailed=false}
            if(!bridge.available)bridge.start();
            ui.networkMenu();
        }
        private function onKey(e:KeyboardEvent):void{
            if(e.keyCode==122){
                e.stopImmediatePropagation();
                try{stage.displayState=stage.displayState==StageDisplayState.NORMAL?StageDisplayState.FULL_SCREEN_INTERACTIVE:StageDisplayState.NORMAL}catch(err:Error){}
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
        private function onUp(e:KeyboardEvent):void{if(e.keyCode==113)f2=false}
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
                case "create":case "join":
                    if(attempt||!inMenu)return;
                    if(!bridge.available){ui.banner("联机组件未就绪，请稍后重试");return}
                    attempt=true;connectAt=getTimer();ui.wait(action=="create");
                    send({t:action,code:action=="create"?"":ui.code});return;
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
                if(m.t=="error"){
                    // A connection error can be queued just before the user
                    // presses Esc. A live helper still acknowledges the leave.
                    if(leaving&&bridge.available)return;
                    leaving=false;helperFailed=!bridge.available;
                    if(attempt)leave(String(m.text),false);
                    else if(inMenu)ui.banner(String(m.text),5200);
                    return;
                }
                if(leaving||!attempt)return;
                switch(m.t){
                case "tick":case "nativeState":case "drain":match.confirm(m);break;
                case "room":
                    ui.code=m.code;
                    if(ui.lead&&!match.active){
                        connectAt=0;match.openRoom(true,ui.code);
                    }
                    break;
                case "negotiating":connectAt=getTimer();break;
                case "online":
                    linked=true;ui.online=true;ui.ping();connectAt=getTimer();
                    if(!ui.lead)match.openRoom(false,ui.code);
                    match.connected();
                    break;
                case "stats":ui.rtt=int(m.ms);ui.ping();break;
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
