package {
    import flash.display.*;
    import flash.events.*;
    import flash.geom.Matrix;
    import flash.text.*;
    import flash.utils.*;

    // The LAN screen keeps its native menu, dialogs, player list and chat.
    // This small overlay only occupies the unused space below those controls.
    public final class RoutePanel extends Sprite {
        private static const GOLD:uint=0xffce61,WHITE:uint=0xfff9ee,MUTED:uint=0xbdbab6;
        private static const GREEN:uint=0xabdf70,WARN:uint=0xffac64;
        private var host:Stage,action:Function,view:String="";
        private var data:Object,busy:Boolean,revealed:Boolean;
        private var hideTimer:uint,timeout:uint,expiry:uint;
        private var serial:uint,lastKey:int;
        private var server:String="",initialized:Boolean;
        public function get configured():Boolean{return server.length>0}
        public function profile(tag:String):void{
            server=tag||"";initialized=true;drawMenu();
        }
        public var p2p:Boolean=false;
        public var route:String="",variation:int=-1;
        public function RoutePanel(st:Stage,cmd:Function){
            host=st;action=cmd;
            host.addEventListener(Event.DEACTIVATE,conceal);
        }
        private function base(w:int,h:int):void{
            removeChildren();graphics.clear();
            var m:Matrix=new Matrix();m.createGradientBox(w,h,Math.PI/2);
            graphics.beginGradientFill(GradientType.LINEAR,[0x211f1d,0x0b0b0d],[.97,.96],[0,255],m);
            graphics.drawRoundRect(0,0,w,h,10,10);graphics.endFill();
            graphics.lineStyle(1,0xe1d4bb,.30);graphics.drawRoundRect(0,0,w,h,10,10);
            graphics.lineStyle();bar(12,0,74,2,0xffb230,1);
        }
        private function bar(px:int,py:int,w:int,h:int,c:uint,opacity:Number):void{
            graphics.beginFill(c,opacity);graphics.drawRect(px,py,w,h);graphics.endFill();
        }
        private function label(s:String,px:int,py:int,w:int,size:int=15,c:uint=WHITE,
                               bold:Boolean=false,align:String="left",holder:Sprite=null):void{
            var t:TextField=new TextField();
            t.defaultTextFormat=new TextFormat("_sans",size,c,bold,null,null,null,null,align);
            t.selectable=false;t.mouseEnabled=false;t.width=w;t.height=size+10;t.text=s;
            while(t.textWidth>w-4&&size>11)t.setTextFormat(new TextFormat("_sans",--size));
            t.x=px;t.y=py;
            (holder?holder:this).addChild(t);
        }
        private function button(k:int,text:String,px:int,py:int,w:int,chosen:Boolean=false,small:Boolean=false):void{
            var b:Sprite=new Sprite(),h:int=small?24:34;
            b.name=String(k);b.x=px;b.y=py;b.buttonMode=true;b.mouseChildren=false;
            b.graphics.beginFill(chosen?0x774218:0x383634,chosen?.85:.82);
            b.graphics.lineStyle(1,chosen?0xffaf39:0xada599,chosen?.95:.46);
            b.graphics.drawRoundRect(0,0,w,h,7,7);b.graphics.endFill();
            var n:int=small?16:21,dx:int=small?5:8,dy:int=small?4:6;
            b.graphics.lineStyle();b.graphics.beginFill(chosen?GOLD:0xd0c9bc);
            b.graphics.drawRoundRect(dx,dy,n,n,4,4);b.graphics.endFill();
            label(String.fromCharCode(k),dx-1,dy-(small?3:2),n+2,small?12:15,0x231e17,true,"center",b);
            label(text,n+dx+3,small?0:3,w-n-dx-8,small?13:17,chosen?GOLD:WHITE,true,"center",b);
            b.addEventListener(MouseEvent.CLICK,click);
            b.addEventListener(MouseEvent.ROLL_OVER,over);
            b.addEventListener(MouseEvent.ROLL_OUT,over);
            addChild(b);
        }
        private function click(e:MouseEvent):void{
            e.stopImmediatePropagation();key(int(e.currentTarget.name),true);
        }
        private function over(e:MouseEvent):void{
            e.currentTarget.alpha=e.type==MouseEvent.ROLL_OUT?1:.78;
        }
        public function showMenu(enabled:Boolean):void{
            if(!enabled){if(view=="menu")dismiss();return}
            if(view=="menu"&&parent)return;
            view="menu";x=53;y=321;host.addChild(this);drawMenu();
        }
        public function dismiss(reset:Boolean=false):void{
            view="";lastKey=0;conceal();
            if(parent)parent.removeChild(this);
            if(busy){stopProbe();action("cancelProbe")}
            if(reset){
                p2p=false;data=null;clearTimeout(expiry);
                route="";variation=-1;
            }
        }
        public function key(k:int,mouse:Boolean=false):Boolean{
            if(view!="menu"||!parent||[82,80,78,73,86].indexOf(k)<0)return false;
            if(!mouse&&lastKey==k)return true;
            if(!mouse)lastKey=k;
            if(k==86){
                conceal();action("configure");
            }else if(k==82){
                p2p=false;conceal();
                if(busy){stopProbe();action("cancelProbe")}
            }else if(k==80){
                p2p=true;
                if((!data||data.nat=="failed")&&!busy)startProbe();
            }else if(k==78&&!busy)startProbe();
            else if(k==73&&hasAddress()){
                if(revealed)conceal();
                else{revealed=true;hideTimer=setTimeout(conceal,8000)}
            }
            drawMenu();return true;
        }
        public function released(k:int):void{if(k==lastKey)lastKey=0}
        private function conceal(e:Event=null):void{
            if(e)lastKey=0;
            clearTimeout(hideTimer);
            if(!revealed)return;
            revealed=false;drawMenu();
        }
        private function startProbe():void{
            conceal();clearTimeout(expiry);data=null;serial++;busy=true;
            timeout=setTimeout(probeFailed,6500);
            action("probe");
        }
        private function stopProbe():void{clearTimeout(timeout);busy=false}
        public function get request():uint{return serial}
        public function probeFailed():void{
            if(!busy)return;
            stopProbe();data={nat:"failed"};drawMenu();
        }
        public function result(m:Object):void{
            if(!busy||uint(m.seq)!=serial||view!="menu")return;
            stopProbe();data=m.probe;
            expiry=setTimeout(expire,120000);drawMenu();
        }
        private function expire():void{data=null;conceal();drawMenu()}
        private function hasAddress():Boolean{return data&&data.nodes&&(data.nodes[0].ip||data.nodes[1].ip)}
        private function address():String{
            if(!hasAddress())return "未获取";
            if(!revealed)return "•••.•••.•••.•••";
            var a:Object=data.nodes[0],b:Object=data.nodes[1];
            if(a.ip&&b.ip&&a.ip!=b.ip)return a.ip+" / "+b.ip;
            return String(a.ip||b.ip);
        }
        private function drawMenu():void{
            if(view!="menu")return;
            var ready:Boolean=Boolean(data&&data.nodes);
            var line:int=ready?232:164;
            base(499,line+38);
            bar(14,line,471,1,0xffffff,.16);
            var text:String=!initialized?"正在读取服务器配置…":configured?
                "服务器  "+server+"    双方编号应相同":"复制服主发来的 BVN1 连接码，再按 V";
            label(text,13,line+7,325,15,configured?GREEN:GOLD,true);
            button(86,configured?"切换服务器":"导入服务器",345,line+7,141,false,true);
            button(82,"仅中转",13,12,137,!p2p);
            button(80,"P2P 优先",159,12,159,p2p);
            button(78,busy?"检测中…":data?"重新检测":"网络检测",333,12,153);
            label(p2p?"双方都选 P2P 会互见内外网 IP。直连不通时自动中转。":
                "仅中转不会向对手发送本机地址。任一方选中转，双方都走中转。",13,51,475,14,p2p?GOLD:WHITE);
            bar(14,78,471,1,0xffffff,.16);
            if(!ready){
                label(busy?"正在从同一 UDP 端口对比两个节点…":data?"网络检测未完成，可按 N 重试。":"公网 IPv4   /   NAT 类型   /   UDP 延迟与波动",13,85,475,16,GOLD,true);
                label(busy?"可以直接建房或加入，无需等待检测。":p2p?"可以直接建房或加入，以房间显示的实际线路为准。":"双方都选 P2P 才会互见公网和内网 IP，直连失败自动中转。",13,113,475,14,WHITE);
                label("P2P 或检测会向哔哩哔哩和 Cloudflare 的 STUN 节点查询地址。",13,139,475,14,MUTED);
                return;
            }
            var a:Object=data.nodes[0],b:Object=data.nodes[1];
            var two:Boolean=Boolean(revealed&&a.ip&&b.ip&&a.ip!=b.ip);
            label("公网 IPv4",13,84,82,15,MUTED);
            label(address(),97,83,two?274:150,16,WHITE,true);
            if(hasAddress())button(73,revealed?"隐藏":"显示 8 秒",two?382:251,84,104,false,true);
            if(!two)label("IPv6  "+(data.ipv6?"本机有":"未检出"),357,85,129,14,MUTED,false,"right");
            label("NAT 类型",13,110,82,15,MUTED);
            label(natName(data.nat),97,110,231,15,GOLD,true);
            label(data.localPort?"本地端口  "+data.localPort:"端口不可用",326,110,160,14,MUTED,false,"right");
            bar(14,137,471,21,0xffffff,.075);
            row(136,["STUN 节点","映射端口","应答","中位延迟","波动"],MUTED,13);
            node(158,"哔哩哔哩",a);node(181,"Cloudflare",b);
            bar(14,207,471,1,0xffffff,.16);
            label(advice(data.nat),13,210,475,14,data.nat=="stable"||data.nat=="public"?GREEN:WARN);
        }
        private function row(ypos:int,values:Array,color:uint,size:int):void{
            label(values[0],17,ypos,101,size,color);
            label(values[1],119,ypos,88,size,color,false,"center");
            label(values[2],209,ypos,68,size,color,false,"center");
            label(values[3],287,ypos,95,size,color,false,"center");
            label(values[4],390,ypos,91,size,color,false,"center");
        }
        private function node(py:int,title:String,d:Object):void{
            row(py,[title,d.changed?"变化":d.port?String(d.port):"—",d.sent?d.received+"/"+d.sent:"未发送",
                d.received?d.median+" ms":"—",d.received>1?d.spread+" ms":"—"],d.received==d.sent&&d.sent>0?WHITE:WARN,14);
        }
        private function natName(n:String):String{
            switch(n){
                case "public":return "未见地址转换";
                case "stable":return "跨节点映射一致";
                case "dependent":return "目标相关映射（疑似对称型）";
                case "variable":return "同一节点映射变化";
                case "egress":return "多出口公网地址";
                case "thin":return "未知（有效应答过少）";
                case "single":return "未知（仅一个有效节点）";
                case "dns":return "未知（节点解析失败）";
                case "socket":return "未知（本机 UDP 不可用）";
            }
            return "未知（未收到有效应答）";
        }
        private function advice(n:String):String{
            if(n=="public"||n=="stable")return "可以尝试直连。此检测不判断入站过滤，实际线路以房间为准。";
            if(n=="dependent")return "跨节点端口不同，跨网直连可能困难。可尝试 P2P 或选仅中转。";
            if(n=="egress"||n=="variable")return "地址或端口不稳定，建议选择仅中转，检查代理或多线网络。";
            if(n=="single"||n=="thin")return "样本不足，无法对比映射。可按 N 重测或直接建房。";
            return "未测出映射。请检查网络权限，或先使用仅中转。";
        }
        public function get nameOfRoute():String{
            switch(route){
                case "local":return "内网直连";
                case "p2p4":return "P2P · IPv4";
                case "p2p6":return "P2P · IPv6";
                case "fallback":return "中转回退";
                case "mixed":case "relay":return "中转";
                case "checking":return "尝试直连";
                case "options":return "协商线路";
            }
            return p2p?"P2P 优先":"仅中转";
        }
        public function room(online:Boolean,rtt:int):void{
            if(view!="room"){dismiss();view="room";x=486;y=214;host.addChild(this)}
            var direct:Boolean=route=="local"||route=="p2p4"||route=="p2p6";
            base(288,104);
            label(online?"实际线路":"连接方式",11,7,98,15,MUTED);
            label(nameOfRoute,107,4,169,18,direct?GREEN:GOLD,true,"right");
            bar(13,35,262,1,0xffffff,.16);
            if(online){
                label(rtt<0?"测量对战延迟中…":"往返  "+rtt+" ms",11,40,146,15,WHITE,true);
                if(rtt>=0)label(variation<0?"波动  —":"波动  "+variation+" ms",150,40,126,15,WHITE,false,"right");
            }else label(route!=""?"正在连接对手…":"等待另一位玩家加入",11,40,267,15,WHITE);
            var hint:String=p2p?"双方都选 P2P 才能直连":"对手看不到你的本机地址";
            if(route=="mixed")hint="双方选择不同，使用中转";
            else if(route=="fallback")hint="直连未通过，已自动中转";
            else if(direct)hint="对战指令由双方直接传输";
            else if(route=="checking")hint="直连不可用时会自动中转";
            label(hint,11,69,267,14,route=="fallback"?WARN:MUTED);
        }
    }
}
