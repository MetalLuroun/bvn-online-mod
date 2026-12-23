package {
    import flash.desktop.*;
    import flash.display.*;
    import flash.events.*;
    import flash.system.System;
    import flash.text.*;
    import flash.utils.*;

    // Adapters for the real LAN screen, join dialog and room. The original
    // menu, buttons, input widgets, player slots and chat remain in control.
    public final class RoomUI {
        private var stage:Stage, match:OriginalMatch, cmd:Function, group:*, panel:*, fields:*, field:*;
        private var current:*,flashTimer:uint,toast:Sprite;
        private var source:Object;
        public var code:String="",screen:String="title",lead:Boolean,online:Boolean;
        public var rtt:int=-1;
        public var routes:RoutePanel;
        public function RoomUI(st:Stage,m:OriginalMatch,action:Function){stage=st;match=m;cmd=action;routes=new RoutePanel(st,action)}
        public function networkMenu():void{
            closeDialog();releaseRoom();
            routes.route="";routes.variation=-1;
            screen="menu";lead=false;online=false;rtt=-1;code="";
            match.enterNetwork();
            attachMenu();
            // The original stage controller can keep the same LANGameState.
            // A cancelled host request has no join dialog to restore its keys.
            // Do this only on return, never while the native profile is open.
            if(group&&match.stages.noneLayer)group.keyEnable=true;
        }
        public function attachMenu():void{
            if(match.scene!="LANGameState")return;
            routes.showMenu(screen=="menu"&&match.stages.noneLayer);
            var root:DisplayObjectContainer=match.stages.currentStage.display;
            for(var i:int=0;i<root.numChildren;i++){
                var g:* =root.getChildAt(i);
                if(getQualifiedClassName(g).split("::").pop()!="SetBtnGroup")continue;
                if(group===g)return;
                group=g;group.keyEnable=true;
                group.addEventListener(match.api(".events::SetBtnEvent").SELECT,onSelect,false,5000,true);
                source={};
                var n:int=0;
                for(var j:int=0;j<group.numChildren;j++){
                    var b:* =group.getChildAt(j);
                    if(getQualifiedClassName(b).split("::").pop()!="SetBtn")continue;
                    source[b.label]=n++;
                }
                return;
            }
        }
        private function onSelect(e:*):void{
            if(!source||!(e.selectedLabel in source))return;
            var idx:int=int(source[e.selectedLabel]);
            if(idx==2){routes.dismiss();return} // the original nickname editor
            e.stopImmediatePropagation();
            if(screen!="menu")return;
            if((idx==0||idx==1)&&!routes.configured){
                banner("先复制服主的 BVN1 连接码，按 V 导入。六位房间码用于加入房间。",4300);return;
            }
            if(idx==0)openDialog();
            if(idx==1)cmd("create");
            if(idx==3)cmd("title");
        }
        public function title():void{
            closeDialog();releaseRoom();routes.dismiss(true);group=null;screen="title";code="";online=false;
        }
        private function openDialog():void{
            if(panel)return;
            routes.dismiss();screen="entry";group.keyEnable=false;
            panel=match.make(".win.views.lan::HostDetailDialog");
            match.stages.addLayer(panel,0,0);
            fields=panel.display;
            fields.txt_name.text="加入网络对战";
            fields.txt_mode.text="输入房主分享的六位房间码";
            fields.txt_time.text="回车加入，Esc 返回";
            fields.pass.visible=true;fields.pass.correct.visible=false;
            field=fields.pass.txt;
            field.displayAsPassword=false;
            field.maxChars=6;field.restrict="A-HJ-NP-Za-hj-np-z2-9";
            field.text="";
            field.addEventListener(Event.CHANGE,changed);
            for(var i:int=0;i<fields.pass.numChildren;i++){
                var old:* =fields.pass.getChildAt(i);
                if(old is StaticText){old.visible=false}
            }
            var label:TextField=new TextField();
            label.defaultTextFormat=new TextFormat("_sans",18,0x792010,true);
            label.text="房间码";label.x=3;label.y=5;label.height=31;label.width=81;
            label.mouseEnabled=false;label.selectable=false;fields.pass.addChild(label);
            fields.btn_join.addEventListener(MouseEvent.CLICK,confirm,false,5000);
            fields.btn_close.addEventListener(MouseEvent.CLICK,cancel,false,5000);
            setTimeout(focusCode,100);
        }
        private function focusCode():void{
            if(field&&screen=="entry")try{field.setFocus()}catch(e:*){}
        }
        private function changed(e:Event=null):void{
            if(!field)return;
            var s:String=String(field.text).toUpperCase().replace(/[^A-HJ-NP-Z2-9]/g,"").substr(0,6);
            if(s!=field.text){field.text=s;field.setSelection(s.length,s.length)}
            fields.pass.correct.visible=s.length==6;
        }
        private function confirm(e:Event=null):void{
            if(e)e.stopImmediatePropagation();
            if(!field||screen!="entry")return;
            changed();
            if(!/^[A-HJ-NP-Z2-9]{6}$/.test(field.text)){
                fields.txt_time.text="请检查六位房间码，不含 0、1、I、O";
                focusCode();return;
            }
            code=field.text;cmd("join");
        }
        private function cancel(e:Event):void{
            e.stopImmediatePropagation();
            if(screen=="entry")closeDialog();else cmd("leave");
        }
        public function closeDialog():void{
            if(!panel)return;
            try{
                fields.btn_join.removeEventListener(MouseEvent.CLICK,confirm);
                fields.btn_close.removeEventListener(MouseEvent.CLICK,cancel);
                field.removeEventListener(Event.CHANGE,changed);
                match.stages.removeLayer(panel);
            }catch(e:*){}
            panel=null;fields=null;field=null;
            if(group)group.keyEnable=true;
            if(screen=="entry")screen="menu";
            stage.focus=stage;
        }
        public function wait(isHost:Boolean):void{
            routes.dismiss();lead=isHost;screen="connecting";
            if(group)group.keyEnable=false;
            if(fields){fields.txt_time.text="正在连接房间…";field.enabled=false}
            else banner("正在创建房间…",15000);
        }
        public function enterRoom():void{
            closeDialog();dropToast();
            screen="room";current=match.room.display;
            current.txt_name.text="房间码   "+code+"    点此复制";
            current.txt_name.selectable=false;current.txt_name.mouseEnabled=true;
            current.txt_name.addEventListener(MouseEvent.CLICK,copyRoom);
            current.btn_start.addEventListener(MouseEvent.CLICK,start,false,5000);
            current.btn_exit.addEventListener(MouseEvent.CLICK,leave,false,5000);
            current.input_chart.addEventListener(FocusEvent.FOCUS_OUT,blur);
            ping();
            match.room.pushChart(lead?"分享房间码，好友加入后按 J 或点 START。":"沿用房主规则，离房后恢复。等待房主开始。",null);
            match.room.pushChart("房主选 1P，客机选 2P，各用本机 1P 按键。",null);
            match.room.pushChart("F8 看延迟，F9 调缓冲，双击 F2 回房。",null);
            stage.focus=stage;
        }
        private function blur(e:Event):void{if(current)match.input.clearInput()}
        public function releaseRoom():void{
            routes.dismiss();
            if(current){
                try{
                    current.txt_name.removeEventListener(MouseEvent.CLICK,copyRoom);
                    current.btn_start.removeEventListener(MouseEvent.CLICK,start);
                    current.btn_exit.removeEventListener(MouseEvent.CLICK,leave);
                    current.input_chart.removeEventListener(FocusEvent.FOCUS_OUT,blur);
                }catch(e:*){}
            }
            current=null;
        }
        public function ping():void{
            if(!current){
                if(screen=="connecting"&&fields&&routes.route!="")fields.txt_time.text=routes.nameOfRoute+" · 正在连接…";
                return;
            }
            current.txt_pass.text=online?routes.nameOfRoute+(rtt<0?" 已连接":"   "+rtt+" ms"):
                routes.route!=""?"连接中…":"等待好友加入";
            routes.room(online,rtt);
        }
        public function copyRoom(e:Event=null):void{
            if(!code)return;
            try{System.setClipboard(code);banner("房间码 "+code+" 已复制",1700)}
            catch(err:Error){banner("房间码   "+code,2500)}
        }
        private function leave(e:MouseEvent):void{e.stopImmediatePropagation();cmd("leave")}
        private function start(e:MouseEvent):void{
            e.stopImmediatePropagation();if(lead&&match.canStart)cmd("start");
        }
        public function key(e:KeyboardEvent):Boolean{
            var k:int=e.keyCode;
            if(screen=="entry"){
                if(k==27){closeDialog();return true}
                if(k==13){confirm();return true}
                return false; // original TextInput receives typing and paste
            }
            if(screen=="connecting"){
                if(k==27)cmd("leave");
                return true;
            }
            if(screen=="menu"&&group&&group.keyEnable&&match.stages.noneLayer&&routes.key(k))return true;
            if(screen=="menu"&&k==27&&group&&group.keyEnable){
                cmd("title");return true;
            }
            if(screen!="room")return false;
            if(k==27&&!match.started){cmd("leave");return true}
            if(current&&stage.focus&&current.input_chart.contains(stage.focus))return false;
            if(k==67&&(e.ctrlKey||e.commandKey)){copyRoom();return true}
            if(k==74||k==13){
                if(lead&&match.canStart)cmd("start");
                return true;
            }
            return false;
        }
        public function banner(s:String,ms:int=3600):void{
            clearTimeout(flashTimer);dropToast();
            var t:TextField=new TextField();
            t.defaultTextFormat=new TextFormat("_sans",16,0xffdf76,true,null,null,null,null,"center");
            t.text=s;t.width=742;t.height=37;t.mouseEnabled=false;t.selectable=false;
            if(t.textWidth>733)t.setTextFormat(new TextFormat("_sans",13));
            toast=new Sprite();toast.mouseChildren=false;toast.mouseEnabled=false;
            var w:Number=Math.min(784,t.textWidth+48);
            toast.graphics.beginFill(0x030204,.87);toast.graphics.drawRect((800-w)/2,0,w,36);
            toast.graphics.endFill();toast.graphics.beginFill(0xcc8627);toast.graphics.drawRect((800-w)/2,35,w,1);toast.graphics.endFill();
            t.x=29;t.y=4;toast.addChild(t);
            stage.addChild(toast);toast.y=screen=="fight"?65:screen=="menu"?8:552;
            flashTimer=setTimeout(dropToast,ms);
        }
        public function dropToast():void{
            if(toast&&toast.parent)toast.parent.removeChild(toast);
            toast=null;
        }
    }
}
