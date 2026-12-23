package {
    import flash.display.Stage;
    import flash.events.KeyboardEvent;
    import flash.text.TextField;
    import flash.text.TextFormat;
    import flash.utils.getTimer;

    // A short in-memory, local sample. No key codes, player IDs or timestamps
    // are sent to the other player or written to disk by the release client.
    public final class InputMeter {
        private var match:OriginalMatch,stage:Stage,line:TextField;
        private var pending:Array=[],samples:Array=[],intervals:Array=[];
        private var sampled:int,played:int,previous:int,refresh:int;
        private var shown:Boolean,held:Boolean,adjusting:Boolean;
        private var previewUntil:int;
        public var delay:uint;

        public function InputMeter(m:OriginalMatch){
            match=m;stage=m.main.I.stage;
            stage.addEventListener(KeyboardEvent.KEY_DOWN,key,false,190000);
            stage.addEventListener(KeyboardEvent.KEY_UP,key,false,190000);
        }
        private function key(e:KeyboardEvent):void{
            if(e.keyCode!=119&&e.keyCode!=120)return;
            if(match.running)e.stopImmediatePropagation();
            if(e.keyCode==120){
                if(e.type==KeyboardEvent.KEY_UP){adjusting=false;return}
                if(!match.running||adjusting)return;
                adjusting=true;delay=(delay+1)%4;
                previewUntil=getTimer()+2400;refresh=0;
                return;
            }
            if(e.type==KeyboardEvent.KEY_UP){held=false;return}
            if(!match.running||held)return;
            held=true;shown=!shown;refresh=previewUntil=0;
            if(!shown)hide();
        }
        public function reset():void{
            pending=[];samples=[];intervals=[];
            sampled=played=previous=refresh=previewUntil=0;
            held=adjusting=false;
            hide();
        }
        private function hide():void{
            if(line&&line.parent)line.parent.removeChild(line);
            line=null;
        }
        public function dispose():void{
            stage.removeEventListener(KeyboardEvent.KEY_DOWN,key);
            stage.removeEventListener(KeyboardEvent.KEY_UP,key);
            hide();
        }
        public function capture(mask:int):void{
            var rising:int=mask&~sampled;
            sampled=mask;
            if(!rising)return;
            var now:int=getTimer();
            for(var i:int=0;i<10;i++)if(rising&(1<<i))pending[i]=now;
        }
        public function applied(mask:int):void{
            var now:int=getTimer(),rising:int=mask&~played;
            played=mask;
            for(var i:int=0;rising&&i<10;i++)if((rising&(1<<i))&&pending[i]!==undefined){
                var dt:int=now-int(pending[i]);
                pending[i]=undefined;
                if(dt>=0&&dt<3000){
                    samples.push(dt);
                    if(samples.length>60)samples.shift();
                }
            }
            if(previous){
                intervals.push(now-previous);
                if(intervals.length>150)intervals.shift();
            }
            previous=now;
            if(!shown&&now>=previewUntil){if(line)hide();return}
            if(now<refresh)return;
            refresh=now+350;
            if(!line){
                line=new TextField();line.selectable=line.mouseEnabled=false;
                line.background=true;line.backgroundColor=0x10131C;
                line.width=616;line.height=22;line.x=92;line.y=81;
                line.defaultTextFormat=new TextFormat("_sans",14,0xB8F5FF,true,null,null,null,null,"center");
                stage.addChild(line);
            }
            var sorted:Array=samples.concat().sort(Array.NUMERIC),n:int=sorted.length;
            var mid:String=n?String(Math.round((sorted[(n-1)>>1]+sorted[n>>1])*.5)):"—";
            var tail:String=n?String(sorted[Math.ceil(.95*n)-1]):"—";
            var stalls:int=0;
            for each(var elapsed:int in intervals)if(elapsed>100)stalls++;
            line.text=match.linkName+"   RTT "+(match.ping<0?"—":match.ping)+" ms    按键 "+mid+" ms    P95 "+tail+" ms    卡顿 "+stalls+"    F9 缓冲 "+delay+" 帧    F8 "+(shown?"隐藏":"常显");
        }
    }
}
