package {
    import flash.display.*;
    import flash.events.Event;
    import flash.text.*;
    import flash.utils.*;

    // Keep the original grid, variant chooser, roster rules, confirm events
    // and LAN result messages. The peer can preview only its own cursor.
    public final class OnlineSelection {
        private var m:OriginalMatch, send:Function, stage:Stage, scene:*, im:*;
        private var own:int, other:int, serial:uint, step:int, sent:int=-1, last:int;
        private var local:DisplayObject, remote:DisplayObject, panel:Sprite;
        private var labels:Array=[], previous:String="", pending:Object={};
        private var groups:Array=[], ids:Dictionary=new Dictionary(), roster:Object={};
        private var sentFace:uint, shownFace:uint;
        public function OnlineSelection(match:OriginalMatch,emit:Function){
            m=match;send=emit;stage=m.main.I.stage;
            own=m.lead?0:1;other=1-own;
            im=m.api(".win.input::InputManager").I;
            stage.addEventListener(Event.ENTER_FRAME,frame,false,17000);
        }
        private function enter():void{
            serial++;step=0;scene=m.stages.currentStage;
            var types:* =m.api(".input::GameInputType");
            var service:* =m.api(".interfaces::GameInterface").instance;
            var role:String=m.lead?types.P1:types.P2;
            var foreign:String=m.lead?types.P2:types.P1;
            var devices:* =service.getGameInput(role);
            var mine:* =m.lead?im.socket_input_p1:im.socket_input_p2;
            var keys:* =m.lead?im.key_p1:im.key_p2;
            // The client maps its own 1P bindings onto the P2 socket.
            // No local keyboard, gamepad or cached socket may drive the
            // other column. Opponent confirmations still use setSelect.
            var routed:* =devices.slice(0,0);
            routed.push(mine);
            m.input.setInput(foreign,devices.slice(0,0));
            m.input.setInput(role,routed);
            keys.setConfig(m.gd.config.key_p1);
            mine.setInputers([keys,m.lead?im.joy_p1:im.joy_p2]);
            panel=new Sprite();panel.mouseEnabled=false;panel.mouseChildren=false;
            panel.x=268;panel.y=528;
            panel.graphics.beginFill(0x09080d,.94);panel.graphics.drawRoundRect(0,0,264,65,8);panel.graphics.endFill();
            for(var i:int=0;i<3;i++){
                var t:TextField=new TextField();
                t.defaultTextFormat=new TextFormat("_sans",i?14:16,i==0?0xffd779:i==1?0x6ce9ff:0xff80d3,true,null,null,null,null,"center");
                t.selectable=false;t.width=264;t.height=23;t.y=i*20;
                panel.addChild(t);labels.push(t);
            }
            stage.addChild(panel);previous="";
        }
        private function exit():void{
            if(!scene)return;
            if(panel.parent)panel.parent.removeChild(panel);
            panel=null;labels=[];scene=null;step=0;local=remote=null;pending={};groups=[];roster={};ids=new Dictionary();
            m.input.initInput();
        }
        public function dispose():void{
            stage.removeEventListener(Event.ENTER_FRAME,frame);
            exit();
        }
        public function map():void{step=3;local=remote=null}
        public function receive(data:Object):void{
            var n:uint=uint(data.seq),page:uint=n&65535;
            if((n>>>16)!=(scene?serial:serial+1)||page<step||page>2||page<1)return;
            pending[n]=data;
        }
        private function attach():void{
            var root:DisplayObjectContainer=scene.display;
            if(!root)return;
            for(var i:int=0;i<root.numChildren;i++){
                var grid:DisplayObjectContainer=root.getChildAt(i) as DisplayObjectContainer;
                if(!grid)continue;
                var cursors:Array=[];
                for(var j:int=0;j<grid.numChildren;j++){
                    var c:DisplayObject=grid.getChildAt(j);
                    if(getQualifiedClassName(c).split("::").pop()=="select_item_mc")cursors.push(c);
                }
                if(cursors.length!=2)continue;
                local=cursors[own];remote=cursors[other];step++;sent=-1;last=0;
                grid.setChildIndex(local,grid.numChildren-1);
                indexPortraits(root);
                return;
            }
        }
        // Resolve only a known local roster entry for the portrait. No
        // nickname, clipboard contents, image or file path goes on the wire.
        private function indexPortraits(root:DisplayObjectContainer):void{
            groups=[];ids=new Dictionary();roster={};sentFace=shownFace=0;
            for(var i:int=0;i<root.numChildren;i++){
                var g:DisplayObject=root.getChildAt(i);
                if(getQualifiedClassName(g).split("::").pop()=="SelectedFighterGroup")groups.push(g);
            }
            if(groups.length!=2)return;
            try{
                var all:Object=step==1?m.api(".data::FighterModel").I.getAllFighters():m.api(".data::AssisterModel").I.getAllAssisters();
                for each(var f:* in all){
                    if(!f||!f.id||!f.name)continue;
                    var key:String=String(f.id),h:uint=5381;
                    for(i=0;i<key.length;i++)h=(h*33)^key.charCodeAt(i);
                    roster[h]=f;
                    ids[String(f.name)]=h;
                    if(f.nameCn)ids[String(f.nameCn)]=h;
                }
            }catch(ignored:Error){roster={};ids=new Dictionary()}
        }
        private function portrait():uint{
            var g:DisplayObjectContainer=groups[own] as DisplayObjectContainer;
            if(!g||!g.numChildren)return 0;
            var row:DisplayObjectContainer=g.getChildAt(g.numChildren-1) as DisplayObjectContainer;
            if(row)for(var i:int=0;i<row.numChildren;i++){
                var t:TextField=row.getChildAt(i) as TextField;
                if(t&&t.text)return uint(ids[t.text]);
            }
            return 0;
        }
        private function frame(e:Event):void{
            if(!m.started||m.scene!="SelectFighterStage"){exit();return}
            if(!scene)enter();
            if(step<2&&(!local||(!local.stage&&!remote.stage)))attach();
            var n:uint=(serial<<16)|step;
            if(step>0&&step<3){
                if(local&&local.stage){
                    var value:int=(Math.max(0,Math.min(4095,Math.round(local.x)))<<16)|Math.max(0,Math.min(1023,Math.round(local.y)));
                    var now:int=getTimer();
                    var face:uint=portrait();
                    if(value!=sent||face!=sentFace||now-last>650){
                        send({t:"phase",step:"cursor",seq:n,picks:value,face:face});sentFace=face;sent=value;last=now;
                    }
                }
                if(remote&&remote.stage&&pending[n]!==undefined){
                    var preview:uint=pending[n].picks;
                    remote.x=preview>>>16;remote.y=preview&65535;
                    var next:uint=uint(pending[n].face);
                    if(next!=shownFace&&groups[other]&&roster[next]){
                        try{groups[other].updateFighter(roster[next]);shownFace=next}catch(ignored:Error){}
                    }
                }
            }
            var a:Boolean=scene.p1SelectFinish,b:Boolean=scene.p2SelectFinish;
            var title:String=step==3?(m.lead?"请选择地图":"等待房主选择地图"):
                (step==2?"选择援助":"选择角色")+"  ·  你是 "+(m.lead?"1P":"2P");
            var state:String=title+a+b;
            if(state==previous)return;
            previous=state;
            labels[0].text=title;
            labels[1].text="1P   房主"+(m.lead?"（你）":"")+"    "+(step==3||a?"已确认":"选择中");
            labels[2].text="2P   客机"+(!m.lead?"（你）":"")+"    "+(step==3||b?"已确认":"选择中");
        }
    }
}
