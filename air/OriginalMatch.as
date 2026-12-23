package {
    import flash.display.*;
    import flash.events.*;
    import flash.net.URLRequest;
    import flash.system.*;
    import flash.utils.*;

    // Only use the public services of the supplied application. The same
    // implementation of the original interface supplies every other method.
    public final class OriginalMatch {
        private var view:Loader, addon:Loader=new Loader(), domain:ApplicationDomain;
        private var service:*, original:*, extended:*, ctrl:*,events:*,side:*,host:*;
        private var notify:Function, send:Function, onMenu:Function;
        private var initialized:Boolean,loadingAddon:Boolean,disposed:Boolean;
        private var entered:Boolean,joined:Boolean,peerOnline:Boolean;
        private var rules:BattleRules,rulesReady:Boolean,blocked:Dictionary;
        private var priorPads:Array,guarded:Object;
        private var clock:ConfirmedInput,picker:OnlineSelection;
        private var loadAt:int,fullAt:int,loaded:uint,peerLoaded:uint,orderSent:Boolean;
        public var main:*,stages:*,gd:*,room:*,lead:Boolean,started:Boolean,active:Boolean;
        public var ready:Boolean;
        public var ping:int=-1,linkName:String="联机";
        public function OriginalMatch(g:Loader,s:Function,n:Function,open:Function){
            view=g;send=s;notify=n;onMenu=open;
            addon.contentLoaderInfo.addEventListener(Event.COMPLETE,install);
            addon.contentLoaderInfo.addEventListener(IOErrorEvent.IO_ERROR,addonFailed);
            addon.contentLoaderInfo.addEventListener(SecurityErrorEvent.SECURITY_ERROR,addonFailed);
        }
        public function api(id:String):* {return domain.getDefinition("net.play5d.game.bvn"+id)}
        public function make(id:String):* {var k:Class=api(id);return new k()}
        public function get scene():String{
            if(!stages)return "";
            return getQualifiedClassName(stages.currentStage).split("::").pop();
        }
        public function get running():Boolean{return active&&scene=="GameStage"}
        public function get canStart():Boolean{return lead&&joined&&entered&&rulesReady&&room&&!started}
        public function get dialogue():* {return api(".ui::GameUI")}
        public function get input():* {return api(".input::GameInputer")}
        public function boot():void{
            if(!initialized){
                try{
                    domain=view?view.contentLoaderInfo.applicationDomain:ApplicationDomain.currentDomain;
                    if(!domain||!domain.hasDefinition("net.play5d.game.bvn::MainGame"))return;
                    main=api("::MainGame");stages=main.stageCtrl;
                    if(!stages)return;
                    service=api(".interfaces::GameInterface");
                    original=service.instance;
                    if(!original)return;
                    gd=api(".data::GameData").I;
                    ctrl=api(".ctrl.game_ctrls::GameCtrl").I;
                    events=api(".events::GameEvent");
                    var conf:* =api(".win.ctrls::LANGameCtrl");
                    if(conf.PORT_TCP!=17511||conf.PORT_UDP_SERVER!=17477||conf.PORT_UDP_CLIENT!=17478)return;
                    initialized=true;
                }catch(e:Error){return}
            }
            if(!loadingAddon){
                loadingAddon=true;
                var path:String=view?"MenuAddon.swf":"app:/BVN-Online/MenuAddon.swf";
                addon.load(new URLRequest(path),new LoaderContext(false,new ApplicationDomain(domain)));
            }
            if(!ready&&extended&&scene=="MenuStage"){
                ready=true;notify("engineReady","");
            }
        }
        private function install(e:Event):void{
            try{
                extended=Object(addon.content).extend(original,onMenu);
                service.instance=extended;
                notify("addon","ONLINE PLAY");
            }catch(err:Error){addonFailed(e)}
        }
        private function addonFailed(e:Event):void{notify("error","联机菜单未载入，请将 BVN-Online 文件夹放在游戏根目录。")}
        public function enterNetwork():void{
            // Only change the labels while the original LAN stage builds.
            // Local LAN is still available, unchanged, through MISC.
            var data:*,saved:Object={};
            try{
                data=api(".win.utils::MultiLangUtils").I.getLangObj().game_ui.btn_data.lan_game;
                for(var name:String in data)if(data[name] is Object)saved[name]=data[name].txt;
                data.join_game.txt="输入房间码加入";
                data.build_game.txt="创建双人房间";
                data.profile.txt="设置昵称";
                data.exit.txt="返回标题";
            }catch(err:Error){}
            try{
                api(".win.ctrls::LANGameCtrl").I.goLANGameState();
            }finally{
                if(data)for(var key:String in saved)data[key].txt=saved[key];
            }
        }
        public function showMenu():void{main.I.goMenu()}
        public function openRoom(isHost:Boolean,code:String):void{
            if(active)return;
            active=true;disposed=false;lead=isHost;
            entered=false;joined=false;started=false;peerOnline=false;
            loadAt=0;loaded=0;peerLoaded=0;orderSent=false;
            rulesReady=false;
            rules=new BattleRules(gd.config,extended);
            host=make(".win.data::HostVO");
            room=make(".win.views.lan::LANRoomState");
            host.ip="127.0.0.1";host.name="DVN  "+code;host.ownerName="1P";
            host.tcpPort=17511;host.udpPort=17477;host.gameMode=2;
            var profile:* =api(".win.data::LanGameModel").I;
            if(!profile.playerName||profile.playerName=="null")profile.playerName=lead?"1P":"2P";
            if(lead)host.ownerName=profile.playerName;
            side=api(lead?".win.ctrls::LANServerCtrl":".win.ctrls::LANClientCtrl").I;
            clock=new ConfirmedInput(this,send,notify);
            picker=new OnlineSelection(this,send);
            listen(true);
            if(lead){
                swapPads(true);
                protect(true);
                side.onPlayerJoinSuccess=onGuest;
                side.startServer(host);
                var listener:* =api(".win.sockets::SocketServer").I;
                if(!listener.connected||listener.port!=host.tcpPort){
                    notify("error","本机对战端口未就绪。请关闭其他游戏窗口后重试。");return;
                }
                stages.goStage(room);room.hostMode();
                room.setStartAble(false);
                notify("room","host");
            }else{
                side.initlize();
                phase("client");
            }
        }
        // Leave local play and guests on the original objects. On a host,
        // reconnect the original input vectors to the guarded sockets before
        // LANServerCtrl can retain either of them.
        private function swapPads(online:Boolean):void{
            if(online==Boolean(priorPads))return;
            var im:* =api(".win.input::InputManager").I;
            if(online){
                guarded=Object(addon.content).pads(api(".win.utils::LANUtils"));
                priorPads=[im.socket_input_p1,im.socket_input_p2];
                im.socket_input_p1=guarded.one;
                im.socket_input_p2=guarded.two;
            }else{
                im.socket_input_p1=priorPads[0];im.socket_input_p2=priorPads[1];
                priorPads=null;guarded=null;
            }
            input.initInput();
        }
        // The native LAN host listens on all interfaces. In online play the
        // only legitimate TCP client is the helper on this same computer.
        private function protect(add:Boolean):void{
            var server:* =api(".win.sockets::SocketServer").I;
            var se:* =api(".win.sockets.events::SocketEvent");
            blocked=add?new Dictionary(true):null;
            for each(var id:String in [se.CLIENT_CONNECT,se.CLIENT_DIS_CONNECT,se.RECEIVE_DATA]){
                if(add)server.addEventListener(id,checkLocal,false,10000);
                else server.removeEventListener(id,checkLocal);
            }
        }
        private function checkLocal(e:*):void{
            if(!blocked||!e.clientSocket)return;
            var c:* =e.clientSocket;
            if(blocked[c]){e.stopImmediatePropagation();return}
            if(!c.connected||c.remoteAddress=="127.0.0.1"||c.remoteAddress=="::1"||c.remoteAddress=="::ffff:127.0.0.1")return;
            blocked[c]=true;e.stopImmediatePropagation();
            try{c.close()}catch(err:Error){}
        }
        private function listen(add:Boolean):void{
            for each(var key:String in ["SELECT_FIGHTER_STEP","SELECT_MAP","SELECT_FIGHTER_FINISH","FIGHT_LOADING","FIGHT_LOADING_START","FIGHT_LOADING_FINISH","SELECT_FIGHTER_INDEX","GAME_START","FIGHT_START","ROUND_START","ROUND_END","GAME_END","GAME_OVER"]){
                if(!(key in events))continue;
                if(add)events.addEventListener(events[key],event);
                else events.removeEventListener(events[key],event);
            }
        }
        private function event(e:*):void{
            if(disposed)return;
            if(e.type==events.GAME_START||e.type==events.ROUND_START)clock.begin();
            if(e.type==events.ROUND_END||e.type==events.GAME_END)clock.end();
            if(e.type==events.FIGHT_LOADING){loadAt=getTimer();fullAt=0;loaded=0;orderSent=false}
            if(e.type==events.SELECT_MAP&&picker)picker.map();
            if(e.type==events.SELECT_FIGHTER_INDEX)orderSent=true;
            if(e.type==events.GAME_START){loadAt=0;peerLoaded=0;notify("live","")}
        }
        public function phase(id:String):void{send({t:"phase",step:id})}
        public function confirm(m:Object):void{if(clock&&active)clock.receive(m)}
        public function connected():void{
            if(!active||peerOnline)return;
            peerOnline=true;
            if(lead)phase("server");
        }
        public function peer(m:Object):void{
            if(disposed||!active)return;
            var id:String=m.step;
            if(id=="cursor"){if(picker)picker.receive(m);return}
            if(id=="entered"&&lead&&!entered){entered=true;send(BattleRules.read(gd.config))}
            if(id=="rules"&&!lead&&entered&&!rulesReady){
                rules.apply(m);
                rulesReady=true;phase("rulesReady");
            }
            if(id=="rulesReady"&&lead&&entered&&!rulesReady){
                rulesReady=true;updateRoom();
            }
            if(id=="start"&&!lead&&rulesReady)started=true;
            if(id=="loaded"&&started)peerLoaded=uint(m.picks);
        }
        private function choiceID():uint{
            var s:String=JSON.stringify([gd.p1Select.fighter1,gd.p2Select.fighter1,
                gd.p1Select.fuzhu,gd.p2Select.fuzhu,gd.selectMap]);
            var h:uint=5381;
            for(var i:int=0;i<s.length;i++)h=(h*33)^s.charCodeAt(i);
            return h?h:1;
        }
        // Single VS has no order to select. The stock LAN client still waits
        // for an order event. Both peers must have confirmed their own order.
        public function loading():void{
            if(!active||disposed||!loadAt||orderSent)return;
            var s:* =stages.currentStage;
            if(getTimer()-loadAt>45000){notify("error","有一方未完成本地载入，请检查客户端后重新建房。");return}
            if(!loadReady(s)||!s.selectFinish())return;
            var order:Array=s.getSort();
            if(!order||!order[0]||!order[1]||order[0].length!=1||order[1].length!=1||
                order[0][0]!=gd.p1Select.fighter1||order[1][0]!=gd.p2Select.fighter1)return;
            if(!loaded){loaded=choiceID();send({t:"phase",step:"loaded",picks:loaded})}
            if(peerLoaded&&peerLoaded!=loaded){notify("error","双方所选角色或地图不同，请重新建房。");return}
            if(!lead&&peerLoaded){
                orderSent=true;
                events.dispatchEvent(events.SELECT_FIGHTER_INDEX,order[1]);
            }
        }
        // LoadingStage.onLoadProgress exposes a per-stage ratio rather than a
        // total. The original changes the step counter and resets this value
        // for fighters, assists and BGM. Wait for the final step to be stable
        // on *both* machines, then allow the native one-second INDEX_FINISH.
        private function loadReady(s:*):Boolean{
            var now:int=getTimer(),elapsed:int=now-loadAt;
            try{
                var status:* =s.display.sltui.bar;
                var steps:Array=/([0-9]+)\s*\/\s*([0-9]+)\D*$/.exec(String(status.txt.text));
                if(status.bar.scaleX<0.9999||steps&&int(steps[1])<int(steps[2])){fullAt=0;return false}
                if(!fullAt){
                    fullAt=now;
                }
                return now-fullAt>=2000&&(steps&&int(steps[1])==int(steps[2])||elapsed>=5200);
            }catch(err:Error){}
            return elapsed>=5200;
        }
        private function onGuest(...args):void{
            if(disposed)return;
            joined=true;updateRoom();
        }
        private function updateRoom():void{
            if(canStart){
                room.setStartAble(true);notify("guest","");
            }
        }
        public function start():void{
            if(!canStart)return;
            started=true;phase("start");
            side.sendStart();
        }
        public function dial(tcp:int,udp:int):void{
            if(lead||disposed||!active||entered||tcp<1024||udp<1024||tcp>65535||udp>65535)return;
            host.tcpPort=tcp;host.udpPort=udp;
            side.join(host,reply);
        }
        private function reply(ok:Boolean, msg:String=null):void{
            if(disposed)return;
            if(!ok){notify("error","原版房间拒绝了加入请求");return}
            try{
                stages.goStage(room);room.clientMode(host);
                entered=true;phase("entered");notify("room","guest");
            }catch(e:Error){notify("error","未能进入原版房间 #"+e.errorID)}
        }
        public function dispose():void{
            if(!active)return;
            disposed=true;active=false;started=false;
            listen(false);
            if(picker){picker.dispose();picker=null}
            if(clock){clock.dispose();clock=null}
            // Leaving an idle room already closes its owner/client in the
            // original LANRoomState destructor. Closing twice raises #2002.
            var roomOwnsSocket:Boolean=scene=="LANRoomState"&&side&&!side.active;
            try{
                if(side&&side.active){
                    if(lead)side.gameQuit();else side.gameEnd();
                    roomOwnsSocket=true;
                }
            }catch(g:Error){}
            try{
                if(lead){side.onPlayerJoinSuccess=null;if(!roomOwnsSocket)side.stopServer()}
                else if(!roomOwnsSocket)side.dispose();
            }catch(d:Error){}
            if(lead)try{protect(false)}catch(p:Error){}
            if(rules){rules.restore();rules=null}
            try{stages.removeAllLayer()}catch(r:Error){}
            if(priorPads)swapPads(false);
            // The LAN controller may put a disconnect notice behind the new
            // stage if it has already detected the other side ending the game.
            try{if(dialogue.showingAlert())dialogue.closeAlert()}catch(a:Error){}
            try{input.clearInput();service.instance.updateInputConfig();input.enabled=true;input.focus()}catch(i:Error){}
            host=null;room=null;side=null;
        }
    }
}
